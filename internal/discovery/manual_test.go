package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"hmm/internal/domain"
)

// fakeMan resolves manuals from a table and renders them by reading the
// file, so editing the file changes what the next rendering returns. An
// absent entry is errNoManual, never an empty success.
type fakeMan struct {
	paths   map[string]string
	renders int
	// override replaces the rendering result when set.
	override func(path string) (capture, error)
}

func (f *fakeMan) locate(ctx context.Context, command string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p, ok := f.paths[command]
	if !ok {
		return "", errNoManual
	}
	return p, nil
}

func (f *fakeMan) render(ctx context.Context, path string) (capture, error) {
	f.renders++
	if f.override != nil {
		return f.override(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return capture{}, err
	}
	return capture{stdout: data}, nil
}

// reporterSetup installs the reporter manual and a sentinel executable.
func reporterSetup(t *testing.T) (testEnv, sentinel, string, *fakeMan) {
	t.Helper()
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	manual := filepath.Join(e.man, "man1", "reporter.1")
	writeFile(t, manual, readFixture(t, "reporter.txt"))
	return e, s, manual, &fakeMan{paths: map[string]string{"reporter": manual}}
}

func cacheFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			out = append(out, path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

func TestAcquireReporterFindsCompactWithSource(t *testing.T) {
	e, s, _, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	acq, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	doc := acq.Document
	if doc.Command != "reporter" || doc.Source != domain.SourceManual || doc.Label != "reporter(1)" {
		t.Fatalf("provenance %q %v %q", doc.Command, doc.Source, doc.Label)
	}
	o := findOption(t, doc.Options, "", "--compact")
	if o.Description != "Omit blank lines" {
		t.Fatalf("description = %q", o.Description)
	}
	if got := doc.Text[o.Excerpt.Start:o.Excerpt.End]; got != "--compact    Omit blank lines" {
		t.Fatalf("excerpt = %q", got)
	}
	if len(acq.Warnings) != 0 || acq.Completeness != Complete {
		t.Fatalf("warnings %v completeness %v", acq.Warnings, acq.Completeness)
	}
	s.assertNeverRan(t)
}

func TestAcquireCacheHitSkipsRendering(t *testing.T) {
	e, s, _, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	first, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	if man.renders != 1 {
		t.Fatalf("renders = %d, want 1 (cache hit must not re-render)", man.renders)
	}
	if !reflect.DeepEqual(first.Document, second.Document) {
		t.Fatalf("cached document differs:\n%+v\n%+v", first.Document, second.Document)
	}
	s.assertNeverRan(t)
}

func TestAcquireSeesChangedManual(t *testing.T) {
	e, s, manual, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(readFixture(t, "reporter.txt")), "Omit blank lines", "Drop every empty line", 1)
	writeFile(t, manual, []byte(edited))
	acq, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	if got := findOption(t, acq.Document.Options, "", "--compact").Description; got != "Drop every empty line" {
		t.Fatalf("description after edit = %q", got)
	}
	// A different size is a new fingerprint. A same-size edit is seen
	// through its new modification time.
	sameSize := strings.Replace(edited, "Drop every empty line", "Skip every empty line", 1)
	writeFile(t, manual, []byte(sameSize))
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(manual, future, future); err != nil {
		t.Fatal(err)
	}
	acq, err = m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	if got := findOption(t, acq.Document.Options, "", "--compact").Description; got != "Skip every empty line" {
		t.Fatalf("description after same-size edit = %q", got)
	}
	if man.renders != 3 {
		t.Fatalf("renders = %d, want 3", man.renders)
	}
	s.assertNeverRan(t)
}

func TestAcquireInvalidatesOnIdentityChanges(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, e testEnv, s sentinel, man *fakeMan)
	}{
		{"locale", func(t *testing.T, e testEnv, s sentinel, man *fakeMan) {
			t.Setenv("LC_ALL", "de_DE.UTF-8")
		}},
		{"executable", func(t *testing.T, e testEnv, s sentinel, man *fakeMan) {
			later := time.Now().Add(2 * time.Hour)
			if err := os.Chtimes(s.path, later, later); err != nil {
				t.Fatal(err)
			}
		}},
		{"executable removed from PATH", func(t *testing.T, e testEnv, s sentinel, man *fakeMan) {
			t.Setenv("PATH", t.TempDir())
		}},
		{"resolved manual path", func(t *testing.T, e testEnv, s sentinel, man *fakeMan) {
			other := filepath.Join(e.man, "man1", "reporter-copy.1")
			writeFile(t, other, readFixture(t, "reporter.txt"))
			man.paths["reporter"] = other
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, s, _, man := reporterSetup(t)
			m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
			if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
				t.Fatal(err)
			}
			tc.change(t, e, s, man)
			if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
				t.Fatal(err)
			}
			if man.renders != 2 {
				t.Fatalf("renders = %d, want 2 after %s change", man.renders, tc.name)
			}
			s.assertNeverRan(t)
		})
	}
}

func TestAcquireRebuildsOtherParserOrSchemaVersions(t *testing.T) {
	for _, field := range []string{fmt.Sprintf(`"parser_version":%d`, ParserVersion), fmt.Sprintf(`"version":%d`, cacheSchemaVersion)} {
		t.Run(field, func(t *testing.T) {
			e, _, _, man := reporterSetup(t)
			m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
			if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
				t.Fatal(err)
			}
			files := cacheFiles(t, e.cacheDir)
			if len(files) != 1 {
				t.Fatalf("cache files = %v", files)
			}
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), field) {
				t.Fatalf("cache entry lacks %s: %s", field, data)
			}
			writeFile(t, files[0], []byte(strings.Replace(string(data), field, field+"99", 1)))
			acq, err := m.Acquire(context.Background(), "reporter")
			if err != nil {
				t.Fatal(err)
			}
			if man.renders != 2 || len(acq.Warnings) != 0 {
				t.Fatalf("renders %d warnings %v; another version is a silent rebuild", man.renders, acq.Warnings)
			}
		})
	}
}

func TestAcquireIgnoresCorruptCache(t *testing.T) {
	for name, corrupt := range map[string]func(t *testing.T, entry string) string{
		"not json": func(*testing.T, string) string { return "{not json" },
		"bad arity": func(_ *testing.T, entry string) string {
			return strings.Replace(entry, `"arity":"none"`, `"arity":"sometimes"`, 1)
		},
		"excerpt range": func(_ *testing.T, entry string) string {
			return strings.Replace(entry, `"excerpt":[`, `"excerpt":[999999,`, 1)
		},
		"value without join": func(t *testing.T, entry string) string {
			return replaceOnce(t, entry, `"arity":"required","join":"equals"`, `"arity":"required","join":"none"`)
		},
		"join without value": func(t *testing.T, entry string) string {
			return replaceOnce(t, entry, `"arity":"none","join":"none"`, `"arity":"none","join":"separate"`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, _, _, man := reporterSetup(t)
			m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
			if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
				t.Fatal(err)
			}
			path := cacheFiles(t, e.cacheDir)[0]
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, []byte(corrupt(t, string(data))))
			acq, err := m.Acquire(context.Background(), "reporter")
			if err != nil {
				t.Fatal(err)
			}
			if len(acq.Warnings) != 1 || acq.Warnings[0].Kind != WarningCacheUnreadable {
				t.Fatalf("warnings = %v", acq.Warnings)
			}
			findOption(t, acq.Document.Options, "", "--compact")
			// The entry was rebuilt and is valid again.
			again, err := m.Acquire(context.Background(), "reporter")
			if err != nil || len(again.Warnings) != 0 || man.renders != 2 {
				t.Fatalf("after rebuild: err %v warnings %v renders %d", err, again.Warnings, man.renders)
			}
		})
	}
}

// replaceOnce replaces the single occurrence of old in s.
func replaceOnce(t *testing.T, s, old, new string) string {
	t.Helper()
	if n := strings.Count(s, old); n != 1 {
		t.Fatalf("%q occurs %d times in %s", old, n, s)
	}
	return strings.Replace(s, old, new, 1)
}

func TestAcquireCacheDisabledTouchesNothing(t *testing.T) {
	e, s, _, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: false}, man)
	for range 2 {
		if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
			t.Fatal(err)
		}
	}
	if man.renders != 2 {
		t.Fatalf("renders = %d, want 2 with the cache disabled", man.renders)
	}
	if _, err := os.Stat(filepath.Join(e.root, "cache")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache directory was created: %v", err)
	}

	// An existing warm cache is neither read nor modified.
	warm := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	if _, err := warm.Acquire(context.Background(), "reporter"); err != nil {
		t.Fatal(err)
	}
	path := cacheFiles(t, e.cacheDir)[0]
	before, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	renders := man.renders
	if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	info2, _ := os.Stat(path)
	if man.renders != renders+1 || string(before) != string(after) || !info.ModTime().Equal(info2.ModTime()) {
		t.Fatalf("disabled cache read or wrote the warm entry")
	}
	s.assertNeverRan(t)
}

func TestAcquireWithoutCacheLocation(t *testing.T) {
	for _, dir := range []string{"", "relative/hmm"} {
		t.Run(dir, func(t *testing.T) {
			e, _, _, man := reporterSetup(t)
			t.Chdir(e.root)
			m := newManuals(ManualSettings{CacheDir: dir, CacheEnabled: true}, man)
			if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(e.root, "relative")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("relative cache dir %q was used: %v", dir, err)
			}
		})
	}
}

func TestAcquireUnwritableCacheContinues(t *testing.T) {
	e, _, _, man := reporterSetup(t)
	if err := os.MkdirAll(filepath.Dir(e.cacheDir), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, e.cacheDir, []byte("a file, not a directory"))
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	acq, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	if len(acq.Warnings) != 1 || acq.Warnings[0].Kind != WarningCacheUnwritable {
		t.Fatalf("warnings = %v", acq.Warnings)
	}
	findOption(t, acq.Document.Options, "", "--compact")
}

func TestCacheIsPrivateAndHoldsOnlyManualData(t *testing.T) {
	e, _, _, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	if _, err := m.Acquire(context.Background(), "reporter"); err != nil {
		t.Fatal(err)
	}
	// Supplied text and probe output never reach the cache.
	if _, err := ReadSupplied("reporter", strings.NewReader("  --secret-marker    imported only\n")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{e.cacheDir, filepath.Join(e.cacheDir, "manuals")} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Errorf("%s mode = %o, want 700", dir, perm)
		}
	}
	files := cacheFiles(t, e.cacheDir)
	if len(files) != 1 || strings.HasPrefix(filepath.Base(files[0]), ".") {
		t.Fatalf("cache files = %v (temporary files must not remain)", files)
	}
	info, _ := os.Stat(files[0])
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("cache file mode = %o, want 600", perm)
	}
	data, _ := os.ReadFile(files[0])
	if strings.Contains(string(data), "secret-marker") {
		t.Fatal("supplied text was cached")
	}
	if !strings.Contains(string(data), `"command":"reporter"`) || !strings.Contains(string(data), "Omit blank lines") {
		t.Fatalf("cache entry = %s", data)
	}
}

func TestAcquireWithoutExecutableStillUsesManual(t *testing.T) {
	e := isolate(t)
	manual := filepath.Join(e.man, "man1", "reporter.1")
	writeFile(t, manual, readFixture(t, "reporter.txt"))
	man := &fakeMan{paths: map[string]string{"reporter": manual}}
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	for range 2 {
		acq, err := m.Acquire(context.Background(), "reporter")
		if err != nil {
			t.Fatal(err)
		}
		findOption(t, acq.Document.Options, "", "--compact")
	}
	if man.renders != 1 {
		t.Fatalf("renders = %d; a manual without an executable is still cacheable", man.renders)
	}
}

func TestAcquireMissingAndEmptyManuals(t *testing.T) {
	e, s, manual, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)

	_, err := m.Acquire(context.Background(), "absent")
	if mse := asMissing(t, err); mse.Reason != ReasonNoManual || mse.Command != "absent" {
		t.Fatalf("missing = %+v", mse)
	}

	writeFile(t, manual, []byte("\n   \n"))
	_, err = m.Acquire(context.Background(), "reporter")
	if r := asMissing(t, err).Reason; r != ReasonEmptyManual {
		t.Fatalf("reason = %v, want ReasonEmptyManual", r)
	}
	if files := cacheFiles(t, e.cacheDir); len(files) != 0 {
		t.Fatalf("empty manual was cached: %v", files)
	}

	man.override = func(string) (capture, error) { return capture{}, errors.New("man exploded") }
	_, err = m.Acquire(context.Background(), "reporter")
	if r := asMissing(t, err).Reason; r != ReasonLookupFailed {
		t.Fatalf("reason = %v, want ReasonLookupFailed", r)
	}
	s.assertNeverRan(t)
}

func TestAcquireIncompleteRenderingIsLabeledAndNotCached(t *testing.T) {
	cases := []struct {
		c      capture
		want   Completeness
		suffix string
	}{
		{capture{timedOut: true, exitCode: -1}, TimedOut, "(timed out; incomplete)"},
		{capture{truncated: true, exitCode: -1}, Truncated, "(truncated at 2 MiB)"},
		{capture{exitCode: 3}, ExitFailed, "(exited with an error)"},
	}
	for _, tc := range cases {
		e, _, _, man := reporterSetup(t)
		man.override = func(path string) (capture, error) {
			c := tc.c
			c.stdout = readFixture(t, "reporter.txt")
			return c, nil
		}
		m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
		acq, err := m.Acquire(context.Background(), "reporter")
		if err != nil {
			t.Fatal(err)
		}
		if acq.Completeness != tc.want || acq.Document.Label != "reporter(1) "+tc.suffix || !acq.ViewerOnly() {
			t.Fatalf("acquisition %v %q options %d", acq.Completeness, acq.Document.Label, len(acq.Document.Options))
		}
		if files := cacheFiles(t, e.cacheDir); len(files) != 0 {
			t.Fatalf("partial result was cached: %v", files)
		}
	}
}

func TestAcquireUnparseableManualStillYieldsDocument(t *testing.T) {
	e, _, manual, man := reporterSetup(t)
	writeFile(t, manual, readFixture(t, "malformed.txt"))
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	acq, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	if !acq.ViewerOnly() || acq.Completeness != Complete || !strings.Contains(acq.Document.Text, "--fast") {
		t.Fatalf("acquisition = %+v", acq)
	}
}

func TestAcquireCancelled(t *testing.T) {
	e, _, _, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.Acquire(ctx, "reporter"); !errors.Is(err, context.Canceled) || errors.Is(err, ErrNoSource) {
		t.Fatalf("err = %v, want cancellation", err)
	}
}

func TestAcquireRejectsPaths(t *testing.T) {
	e, _, _, man := reporterSetup(t)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, man)
	for _, name := range []string{"../reporter", "/usr/bin/reporter", "-k", ""} {
		if _, err := m.Acquire(context.Background(), name); !errors.Is(err, ErrInvalidCommand) {
			t.Errorf("Acquire(%q) err = %v", name, err)
		}
	}
}

func TestManualLabel(t *testing.T) {
	cases := map[string]string{
		"/usr/share/man/man1/grep.1.gz": "grep(1)",
		"/usr/share/man/man8/grep.8":    "grep(8)",
		"/opt/man/man1/grep.1p.bz2":     "grep(1p)",
		"/somewhere/grep":               "grep manual",
		"/somewhere/grep.txt":           "grep manual",
	}
	for path, want := range cases {
		if got := manualLabel("grep", path); got != want {
			t.Errorf("manualLabel(%q) = %q, want %q", path, got, want)
		}
	}
}
