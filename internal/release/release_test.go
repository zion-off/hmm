package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for text, want := range map[string]string{"0.3.0": "0.3.0", "v1.20.3": "1.20.3"} {
		v, err := ParseVersion(text)
		if err != nil || v.String() != want {
			t.Errorf("ParseVersion(%q) = %v, %v; want %s", text, v, err, want)
		}
	}
	for _, text := range []string{"dev", "", "1.2", "1.2.3.4", "01.2.3", "v1.2.3-rc1", "1.-2.3", "a.b.c"} {
		if _, err := ParseVersion(text); !errors.Is(err, ErrNotARelease) {
			t.Errorf("ParseVersion(%q) error = %v, want ErrNotARelease", text, err)
		}
	}
}

func TestVersionCompareIsNumeric(t *testing.T) {
	v := func(s string) Version {
		t.Helper()
		out, err := ParseVersion(s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.3.0", "0.3.0", 0},
		{"0.2.9", "0.3.0", -1},
		{"0.10.0", "0.9.0", 1},
		{"1.0.0", "0.99.99", 1},
		{"0.3.1", "0.3.10", -1},
	} {
		if got := v(c.a).Compare(v(c.b)); got != c.want {
			t.Errorf("%s vs %s = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestPlatformFor(t *testing.T) {
	p, ok := PlatformFor("darwin", "arm64")
	if !ok || ArchiveName(Version{0, 3, 0}, p) != "hmm_0.3.0_darwin_arm64.tar.gz" {
		t.Fatalf("darwin/arm64 = %v, %v", p, ok)
	}
	for _, c := range [][2]string{{"windows", "amd64"}, {"linux", "386"}, {"freebsd", "arm64"}} {
		if _, ok := PlatformFor(c[0], c[1]); ok {
			t.Errorf("%s/%s has no published build", c[0], c[1])
		}
	}
}

// archiveOf builds a release archive holding the given tar entries.
func archiveOf(t *testing.T, entries ...*tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, h := range entries {
		body := []byte("content of " + h.Name)
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write(body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sumOf(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func TestBinaryReadsOnlyTheRegularHmmFile(t *testing.T) {
	archive := archiveOf(t,
		&tar.Header{Name: "README", Typeflag: tar.TypeReg, Mode: 0o644},
		&tar.Header{Name: "hmm", Typeflag: tar.TypeSymlink, Linkname: "/bin/sh"},
		&tar.Header{Name: "hmm", Typeflag: tar.TypeReg, Mode: 0o755},
	)
	got, err := Binary(archive)
	if err != nil || string(got) != "content of hmm" {
		t.Fatalf("Binary = %q, %v", got, err)
	}
	if _, err := Binary(archiveOf(t, &tar.Header{Name: "README", Typeflag: tar.TypeReg})); err == nil {
		t.Fatal("an archive without hmm must fail")
	}
	if _, err := Binary([]byte("not gzip")); err == nil {
		t.Fatal("a file that isn't gzip must fail")
	}
}

func TestVerify(t *testing.T) {
	archive := []byte("archive bytes")
	name := "hmm_0.3.0_linux_amd64.tar.gz"
	good := sumOf(archive) + "  " + name + "\n" + sumOf([]byte("other")) + "  checksums-other\n"
	if err := Verify(archive, []byte(good), name); err != nil {
		t.Fatalf("matching checksum: %v", err)
	}
	for label, checksums := range map[string]string{
		"mismatch":      sumOf([]byte("tampered")) + "  " + name + "\n",
		"missing entry": sumOf(archive) + "  hmm_0.3.0_darwin_arm64.tar.gz\n",
		"empty":         "",
	} {
		if err := Verify(archive, []byte(checksums), name); !errors.Is(err, ErrChecksum) {
			t.Errorf("%s: error = %v, want ErrChecksum", label, err)
		}
	}
}

// TestReleaseWorkflowPublishesWhatUpdateFetches: every installed hmm
// carries the asset names it fetches, so the release workflow must keep
// building the same platforms, archive names, archive layout and
// checksums file.
func TestReleaseWorkflowPublishesWhatUpdateFetches(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)
	m := regexp.MustCompile(`for target in ([^;\n]+); do`).FindStringSubmatch(workflow)
	if m == nil {
		t.Fatal("release.yml has no target loop")
	}
	built := strings.Fields(m[1])
	var want []string
	for _, p := range published {
		want = append(want, p.OS+"/"+p.Arch)
	}
	slices.Sort(built)
	slices.Sort(want)
	if !slices.Equal(built, want) {
		t.Errorf("release.yml builds %v, update fetches %v", built, want)
	}
	for _, line := range []string{
		`name=hmm_${version}_${os}_${arch}`,
		`-o "dist/$name/hmm"`,
		`tar -C "dist/$name" -czf "dist/$name.tar.gz" hmm`,
		`sha256sum ./*.tar.gz | sed 's| \./| |' > ` + ChecksumsName,
	} {
		if !strings.Contains(workflow, line) {
			t.Errorf("release.yml no longer has %q", line)
		}
	}
	if got := ArchiveName(Version{1, 2, 3}, Platform{OS: "linux", Arch: "arm64"}); got != "hmm_1.2.3_linux_arm64.tar.gz" {
		t.Errorf("ArchiveName = %q", got)
	}
}
