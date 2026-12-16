package shell

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// fakeReleases serves GitHub's release URLs for install.sh: the latest
// release redirect, and each release's archives and checksums.txt. Each
// archive holds an hmm that only reports its version.
type fakeReleases struct {
	mu        sync.Mutex
	latest    string // tag, such as v1.2.3; empty when there is no release
	badSums   bool
	downloads []string
}

func (f *fakeReleases) setLatest(tag string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest = tag
}

func (f *fakeReleases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/releases/latest" && f.latest == "":
		http.Redirect(w, r, "/releases", http.StatusFound)
	case r.URL.Path == "/releases/latest":
		http.Redirect(w, r, "/releases/tag/"+f.latest, http.StatusFound)
	case r.URL.Path == "/releases" || strings.HasPrefix(r.URL.Path, "/releases/tag/"):
		w.WriteHeader(http.StatusOK)
	case strings.HasPrefix(r.URL.Path, "/releases/download/"):
		tag, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/releases/download/"), "/")
		f.downloads = append(f.downloads, tag+"/"+file)
		archive := archiveName(tag)
		data := fakeArchive(strings.TrimPrefix(tag, "v"))
		switch file {
		case archive:
			_, _ = w.Write(data)
		case "checksums.txt":
			sum := sha256.Sum256(data)
			if f.badSums {
				sum = sha256.Sum256([]byte("other"))
			}
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), archive)
		default:
			http.NotFound(w, r)
		}
	default:
		http.NotFound(w, r)
	}
}

func archiveName(tag string) string {
	return fmt.Sprintf("hmm_%s_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH)
}

func fakeArchive(version string) []byte {
	script := "#!/bin/sh\n[ \"$1\" = --version ] && echo 'hmm " + version + "'\n"
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "hmm", Mode: 0o755, Size: int64(len(script))})
	_, _ = tw.Write([]byte(script))
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// installer runs install.sh against fake releases with its own HOME.
type installer struct {
	t     *testing.T
	home  string
	shell string
	path  string
	srv   *httptest.Server
	fake  *fakeReleases
}

func newInstaller(t *testing.T, shell string) *installer {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("install.sh supports macOS and Linux")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl is not installed")
	}
	fake := &fakeReleases{latest: "v1.2.3"}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return &installer{t: t, home: t.TempDir(), shell: shell, path: "/usr/bin:/bin:/usr/sbin:/sbin", srv: srv, fake: fake}
}

func (in *installer) bin() string { return filepath.Join(in.home, ".local", "bin") }

// run runs the script and returns its combined output and whether it
// succeeded.
func (in *installer) run(env ...string) (string, bool) {
	in.t.Helper()
	cmd := exec.Command("sh", "../install.sh")
	cmd.Env = append([]string{
		"HOME=" + in.home,
		"PATH=" + in.path,
		"SHELL=/bin/" + in.shell,
		"HMM_REPO_URL=" + in.srv.URL,
	}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func (in *installer) mustRun(env ...string) string {
	in.t.Helper()
	out, ok := in.run(env...)
	if !ok {
		in.t.Fatalf("install.sh failed:\n%s", out)
	}
	return out
}

func (in *installer) version() string {
	in.t.Helper()
	out, err := exec.Command(filepath.Join(in.bin(), "hmm"), "--version").Output()
	if err != nil {
		in.t.Fatalf("installed hmm: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func (in *installer) file(rel string) string {
	in.t.Helper()
	data, err := os.ReadFile(filepath.Join(in.home, rel))
	if err != nil {
		in.t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

const widgetLine = `eval "$(hmm init zsh)"`

func TestInstallSetsUpZsh(t *testing.T) {
	in := newInstaller(t, "zsh")
	out := in.mustRun()
	if got := in.version(); got != "hmm 1.2.3" {
		t.Fatalf("installed version = %q, want hmm 1.2.3", got)
	}
	pathLine := `export PATH="` + in.bin() + `:$PATH"`
	want := "\n# hmm\n" + pathLine + "\n" + widgetLine + "\n"
	if got := in.file(".zshrc"); got != want {
		t.Fatalf(".zshrc = %q, want %q", got, want)
	}
	for _, line := range []string{
		"✔  installed ~/.local/bin/hmm 1.2.3",
		"✔  added ~/.local/bin to your PATH in ~/.zshrc",
		"✔  added the Ctrl+X widgets to ~/.zshrc",
		"└  Done. Restart your shell or run: exec zsh",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}
}

func TestInstallAgainChangesNothing(t *testing.T) {
	in := newInstaller(t, "zsh")
	in.mustRun()
	rc := in.file(".zshrc")
	downloads := len(in.fake.downloads)
	out := in.mustRun()
	if !strings.Contains(out, "hmm 1.2.3 is already installed") || !strings.Contains(out, "the Ctrl+X widgets are set up in ~/.zshrc") {
		t.Fatalf("second run output:\n%s", out)
	}
	if got := in.file(".zshrc"); got != rc {
		t.Fatalf("second run changed .zshrc:\n%s", got)
	}
	if len(in.fake.downloads) != downloads {
		t.Fatalf("second run downloaded %q", in.fake.downloads[downloads:])
	}
}

func TestInstallUpdatesToTheLatestRelease(t *testing.T) {
	in := newInstaller(t, "zsh")
	in.mustRun()
	in.fake.setLatest("v1.3.0")
	out := in.mustRun()
	if got := in.version(); got != "hmm 1.3.0" {
		t.Fatalf("version after update = %q, want hmm 1.3.0", got)
	}
	if !strings.Contains(out, "updated ~/.local/bin/hmm from 1.2.3 to 1.3.0") {
		t.Fatalf("update output:\n%s", out)
	}
	if n := strings.Count(in.file(".zshrc"), widgetLine); n != 1 {
		t.Fatalf(".zshrc has the widget line %d times", n)
	}
}

func TestInstallPinsAVersion(t *testing.T) {
	in := newInstaller(t, "zsh")
	in.fake.setLatest("v2.0.0")
	in.mustRun("HMM_VERSION=v1.2.3")
	if got := in.version(); got != "hmm 1.2.3" {
		t.Fatalf("pinned install = %q, want hmm 1.2.3", got)
	}
}

func TestInstallRefusesABadChecksum(t *testing.T) {
	in := newInstaller(t, "zsh")
	in.fake.badSums = true
	out, ok := in.run()
	if ok || !strings.Contains(out, "■  checksum mismatch") {
		t.Fatalf("install with a bad checksum succeeded or said:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(in.bin(), "hmm")); err == nil {
		t.Fatal("a binary with a bad checksum was installed")
	}
}

func TestInstallWithoutAReleaseFails(t *testing.T) {
	in := newInstaller(t, "zsh")
	in.fake.setLatest("")
	if out, ok := in.run(); ok || !strings.Contains(out, "■  no release found") {
		t.Fatalf("install without a release succeeded or said:\n%s", out)
	}
}

func TestInstallInBashAddsOnlyThePath(t *testing.T) {
	in := newInstaller(t, "bash")
	out := in.mustRun()
	if got, want := in.file(".bashrc"), "\n# hmm\nexport PATH=\""+in.bin()+":$PATH\"\n"; got != want {
		t.Fatalf(".bashrc = %q, want %q", got, want)
	}
	if !strings.Contains(out, "▲  the Ctrl+X widgets need Zsh") {
		t.Fatalf("bash output doesn't say the widgets need Zsh:\n%s", out)
	}
}

func TestInstallOnPathAddsOnlyTheWidgets(t *testing.T) {
	in := newInstaller(t, "zsh")
	in.path = in.bin() + ":" + in.path
	in.mustRun()
	if got, want := in.file(".zshrc"), "\n# hmm\n"+widgetLine+"\n"; got != want {
		t.Fatalf(".zshrc = %q, want %q", got, want)
	}
}

func TestInstallInAnotherShellEditsNoFiles(t *testing.T) {
	in := newInstaller(t, "fish")
	out := in.mustRun()
	if !strings.Contains(out, "▲  ~/.local/bin is not on your PATH") {
		t.Fatalf("output doesn't say how to add the PATH:\n%s", out)
	}
	entries, err := os.ReadDir(in.home)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != ".local" {
			t.Errorf("install created %s in HOME", e.Name())
		}
	}
}
