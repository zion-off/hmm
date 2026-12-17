package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"hmm/internal/release"
)

// fakeRelease serves one release of hmm the way GitHub does: a redirect
// from releases/latest to the tag, then the linux/amd64 archive and its
// checksums under releases/download.
type fakeRelease struct {
	srv       *httptest.Server
	downloads atomic.Int32
}

func newFakeRelease(t *testing.T, tag string, binary []byte, checksums func(name string, archive []byte) string) *fakeRelease {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "hmm", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := buf.Bytes()
	name := "hmm_" + strings.TrimPrefix(tag, "v") + "_linux_amd64.tar.gz"
	f := &fakeRelease{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			http.Redirect(w, r, "/releases/tag/"+tag, http.StatusFound)
		case "/releases/download/" + tag + "/" + name:
			f.downloads.Add(1)
			_, _ = w.Write(archive)
		case "/releases/download/" + tag + "/checksums.txt":
			f.downloads.Add(1)
			_, _ = w.Write([]byte(checksums(name, archive)))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func goodChecksums(name string, archive []byte) string {
	s := sha256.Sum256(archive)
	return hex.EncodeToString(s[:]) + "  " + name + "\n"
}

// installed writes an executable standing in for the running hmm.
func installed(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hmm")
	if err := os.WriteFile(path, []byte("old hmm"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *fakeRelease) update(t *testing.T, current, path string) (exitStatus, string, string) {
	t.Helper()
	u := updater{
		source:  release.Source{URL: f.srv.URL, Client: f.srv.Client()},
		current: current,
		path:    path,
		goos:    "linux",
		goarch:  "amd64",
	}
	var stdout, stderr bytes.Buffer
	status := u.run(context.Background(), &stdout, &stderr)
	return status, stdout.String(), stderr.String()
}

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestUpdateInstallsTheLatestRelease(t *testing.T) {
	f := newFakeRelease(t, "v0.4.0", []byte("new hmm"), goodChecksums)
	path := installed(t)
	status, stdout, stderr := f.update(t, "0.3.0", path)
	if status != exitOK || stderr != "" {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if !strings.Contains(stdout, "from 0.3.0 to 0.4.0") {
		t.Errorf("stdout = %q", stdout)
	}
	if got := contents(t, path); got != "new hmm" {
		t.Fatalf("installed %q, want the release's hmm", got)
	}
}

func TestUpdateDoesNothingWhenCurrent(t *testing.T) {
	for current, want := range map[string]string{
		"0.4.0": "is the latest release",
		"0.5.0": "is newer than the latest release",
	} {
		t.Run(current, func(t *testing.T) {
			f := newFakeRelease(t, "v0.4.0", []byte("new hmm"), goodChecksums)
			path := installed(t)
			status, stdout, _ := f.update(t, current, path)
			if status != exitOK || !strings.Contains(stdout, want) {
				t.Fatalf("status %d, stdout %q; want %q", status, stdout, want)
			}
			if f.downloads.Load() != 0 || contents(t, path) != "old hmm" {
				t.Fatalf("downloads %d, contents %q; want nothing touched", f.downloads.Load(), contents(t, path))
			}
		})
	}
}

func TestUpdateRefusesABadChecksum(t *testing.T) {
	for label, checksums := range map[string]func(string, []byte) string{
		"mismatch": func(name string, _ []byte) string { return goodChecksums(name, []byte("tampered")) },
		"missing":  func(string, []byte) string { return "" },
	} {
		t.Run(label, func(t *testing.T) {
			f := newFakeRelease(t, "v0.4.0", []byte("new hmm"), checksums)
			path := installed(t)
			status, stdout, stderr := f.update(t, "0.3.0", path)
			if status != exitError || stdout != "" || !strings.Contains(stderr, "nothing was installed") {
				t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
			}
			if got := contents(t, path); got != "old hmm" {
				t.Fatalf("installed %q despite the checksum", got)
			}
		})
	}
}

func TestUpdateRefusesABuildFromSource(t *testing.T) {
	f := newFakeRelease(t, "v0.4.0", []byte("new hmm"), goodChecksums)
	path := installed(t)
	status, _, stderr := f.update(t, "dev", path)
	if status != exitError || !strings.Contains(stderr, "built from source") {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if f.downloads.Load() != 0 || contents(t, path) != "old hmm" {
		t.Fatal("a build from source must not be replaced")
	}
}

func TestUpdateTakesNoArguments(t *testing.T) {
	if status, _, stderr := runArgs(t, "update", "now"); status != exitError || !strings.Contains(stderr, "unexpected arguments") {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
}
