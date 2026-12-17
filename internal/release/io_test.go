package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSourceReadsTheLatestTagAndFetchesAssets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old/hmm/releases/latest":
			// A renamed repository redirects to its new name first.
			http.Redirect(w, r, "/o/hmm/releases/latest", http.StatusMovedPermanently)
		case "/o/hmm/releases/latest":
			http.Redirect(w, r, "/o/hmm/releases/tag/v0.4.1", http.StatusFound)
		case "/o/hmm/releases/tag/v0.4.1":
			t.Error("Latest followed the redirect")
		case "/o/hmm/releases/download/v0.4.1/checksums.txt":
			_, _ = w.Write([]byte("sums"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	src := Source{URL: srv.URL + "/o/hmm/", Client: srv.Client()}
	v, err := src.Latest(context.Background())
	if err != nil || v.String() != "0.4.1" {
		t.Fatalf("Latest = %v, %v", v, err)
	}
	moved, err := Source{URL: srv.URL + "/old/hmm", Client: srv.Client()}.Latest(context.Background())
	if err != nil || moved != v {
		t.Fatalf("Latest through a moved repository = %v, %v", moved, err)
	}
	got, err := src.Fetch(context.Background(), v, ChecksumsName)
	if err != nil || string(got) != "sums" {
		t.Fatalf("Fetch = %q, %v", got, err)
	}
	if _, err := src.Fetch(context.Background(), v, "missing.tar.gz"); err == nil {
		t.Fatal("a missing asset must fail")
	}
}

func TestLatestFailsWithoutARelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirects-elsewhere/releases/latest" {
			http.Redirect(w, r, "/somewhere", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	for _, repo := range []string{"/none", "/redirects-elsewhere"} {
		if _, err := (Source{URL: srv.URL + repo, Client: srv.Client()}).Latest(context.Background()); err == nil {
			t.Errorf("%s: want an error", repo)
		}
	}
}

func TestInstallReplacesTheFileWhole(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hmm")
	if err := os.WriteFile(path, []byte("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Install(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new" {
		t.Fatalf("contents = %q, %v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, %v; want 0755", info.Mode(), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("directory holds %v (%v), want only hmm", entries, err)
	}
}

func TestInstallIntoAnUnwritableDirectoryLeavesTheOldFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "hmm")
	if err := os.WriteFile(path, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if err := Install(path, []byte("new")); err == nil {
		t.Fatal("want an error")
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Fatalf("contents = %q, want the old file", data)
	}
}
