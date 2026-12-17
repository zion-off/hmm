package discovery

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// cachingProber is a Prober that remembers help under e's cache.
func cachingProber(e testEnv) *Prober {
	return NewProber(ProbeSettings{CacheDir: e.cacheDir, CacheEnabled: true})
}

// recall plans a probe of reporter with words and returns what the cache
// remembers for it, failing the test on a warning.
func recall(t *testing.T, p *Prober, words ...string) (Acquisition, bool) {
	t.Helper()
	plan, err := p.Plan("reporter", words)
	if err != nil {
		t.Fatal(err)
	}
	acq, ok := p.Recall(plan)
	if len(acq.Warnings) > 0 {
		t.Fatalf("recall warned: %v", acq.Warnings)
	}
	return acq, ok
}

// approve runs an approved probe of s with words to completion.
func approve(t *testing.T, s sentinel, p *Prober, words ...string) Acquisition {
	t.Helper()
	acq, err := runProbeWords(t, s, p, endsOnItsOwn, words)
	if err != nil {
		t.Fatal(err)
	}
	if acq.Completeness != Complete || len(acq.Warnings) > 0 {
		t.Fatalf("approved probe: completeness %v, warnings %v", acq.Completeness, acq.Warnings)
	}
	return acq
}

// probeEntries lists the files in the remembered-help directory.
func probeEntries(t *testing.T, e testEnv) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(e.cacheDir, "probes"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestApprovedHelpIsRecalledWithoutRunning(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	if _, ok := recall(t, cachingProber(e)); ok {
		t.Fatal("recalled help that was never approved")
	}
	approved := approve(t, s, cachingProber(e))
	s.reset(t)

	acq, ok := recall(t, cachingProber(e))
	if !ok {
		t.Fatal("approved help was not remembered")
	}
	s.assertNeverRan(t)
	doc := acq.Document
	if doc.Source != approved.Document.Source || doc.Label != "reporter --help" || doc.Text != approved.Document.Text || acq.Completeness != Complete {
		t.Fatalf("recalled %v %q completeness %v", doc.Source, doc.Label, acq.Completeness)
	}
	if doc.Synopsis != approved.Document.Synopsis || doc.Purpose != approved.Document.Purpose {
		t.Fatalf("synopsis %q purpose %q", doc.Synopsis, doc.Purpose)
	}
	if o := findOption(t, doc.Options, "", "--compact"); o.Description != "Omit blank lines" {
		t.Fatalf("--compact description = %q", o.Description)
	}
	if _, err := os.Stat(filepath.Join(e.cacheDir, "manuals")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the prober touched the manual cache: %v", err)
	}
}

func TestRememberedHelpIsForgottenWhenTheExecutableChanges(t *testing.T) {
	cases := map[string]func(t *testing.T, e testEnv, s sentinel){
		"size": func(t *testing.T, e testEnv, s sentinel) {
			appendFile(t, s.path, "# upgraded\n")
		},
		"modification time": func(t *testing.T, e testEnv, s sentinel) {
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(s.path, later, later); err != nil {
				t.Fatal(err)
			}
		},
		"resolved path": func(t *testing.T, e testEnv, s sentinel) {
			// Same bytes and times under another name, as an upgrade
			// that swaps a symlink does.
			target := filepath.Join(e.root, "reporter-1")
			if err := os.Rename(s.path, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, s.path); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e := isolate(t)
			s := writeSentinel(t, e.bin, "reporter", reporterHelp)
			approve(t, s, cachingProber(e))
			if _, ok := recall(t, cachingProber(e)); !ok {
				t.Fatal("approved help was not remembered")
			}
			change(t, e, s)
			if _, ok := recall(t, cachingProber(e)); ok {
				t.Fatal("help was recalled for a changed executable")
			}
		})
	}
}

func TestRememberedHelpFollowsTheLocale(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	approve(t, s, cachingProber(e))
	t.Setenv("LANG", "de_DE.UTF-8")
	if _, ok := recall(t, cachingProber(e)); ok {
		t.Fatal("help was recalled under another locale")
	}
}

func TestSubcommandWordsAreRememberedApart(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterChainHelp)
	approve(t, s, cachingProber(e), "compose")
	if _, ok := recall(t, cachingProber(e), "compose"); !ok {
		t.Fatal("help for reporter compose was not remembered")
	}
	for _, words := range [][]string{nil, {"compose", "up"}, {"up"}} {
		if _, ok := recall(t, cachingProber(e), words...); ok {
			t.Errorf("help for reporter compose was recalled for words %q", words)
		}
	}
	approve(t, s, cachingProber(e), "compose", "up")
	if got := probeEntries(t, e); len(got) != 2 {
		t.Fatalf("entries = %q, want one per command and words", got)
	}
	acq, ok := recall(t, cachingProber(e), "compose", "up")
	if !ok || acq.Document.Label != "reporter compose up --help" {
		t.Fatalf("recalled %v %q", ok, acq.Document.Label)
	}
}

func TestRememberedEntryHoldsOnlyTheExecutableWordsAndHelp(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterChainHelp)
	approve(t, s, cachingProber(e), "compose")
	names := probeEntries(t, e)
	if len(names) != 1 {
		t.Fatalf("entries = %q", names)
	}
	dir := filepath.Join(e.cacheDir, "probes")
	path := filepath.Join(dir, names[0])
	for p, want := range map[string]fs.FileMode{dir: 0o700, path: 0o600} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %v, want %v", p, got, want)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]json.RawMessage
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "record", rec, "version", "identity", "document")
	var id map[string]json.RawMessage
	if err := json.Unmarshal(rec["identity"], &id); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "identity", id, "command", "words", "executable", "locale", "parser_version")
	var exe map[string]json.RawMessage
	if err := json.Unmarshal(id["executable"], &exe); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "executable", exe, "path", "size", "mtime_ns")
	var words []string
	if err := json.Unmarshal(id["words"], &words); err != nil || !slices.Equal(words, []string{"compose"}) {
		t.Fatalf("words = %s (%v)", id["words"], err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(rec["document"], &doc); err != nil {
		t.Fatal(err)
	}
	for key := range doc {
		if !slices.Contains([]string{"label", "text", "purpose", "synopsis", "options"}, key) {
			t.Errorf("the document holds an unexpected field %q", key)
		}
	}
}

func assertKeys(t *testing.T, what string, m map[string]json.RawMessage, want ...string) {
	t.Helper()
	var got []string
	for key := range m {
		got = append(got, key)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s fields = %q, want %q", what, got, want)
	}
}

func TestIncompleteHelpIsNeverRemembered(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		limits limits
		end    fixtureEnd
	}{
		{"timeout", reporterHelp + "\nready\nexec sleep 30", limits{timeout: 500 * time.Millisecond, maxBytes: 1 << 20}, endsByTimeout},
		{"truncation", reporterHelp + "\nready\n" + reporterHelp, limits{timeout: 2 * time.Second, maxBytes: 90}, endsOnItsOwn},
		{"failing exit", reporterHelp + "\nready\nexit 2", defaultLimits(), endsOnItsOwn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := isolate(t)
			s := writeSentinel(t, e.bin, "reporter", tc.body)
			p := cachingProber(e)
			p.limits = tc.limits
			acq, err := runProbe(t, s, p, tc.end)
			if err != nil {
				t.Fatal(err)
			}
			if acq.Completeness == Complete {
				t.Fatal("the fixture's output was complete")
			}
			if _, ok := recall(t, cachingProber(e)); ok {
				t.Fatal("incomplete help was remembered")
			}
			if got := probeEntries(t, e); len(got) != 0 {
				t.Fatalf("entries = %q, want none", got)
			}
		})
	}
}

func TestHelpFromAnExecutableChangedAfterPlanningIsNotRemembered(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	p := cachingProber(e)
	plan, err := p.Plan("reporter", nil)
	if err != nil {
		t.Fatal(err)
	}
	appendFile(t, s.path, "# replaced while the prompt was open\n")
	acq, err := p.Run(t.Context(), plan)
	if err != nil {
		t.Fatal(err)
	}
	findOption(t, acq.Document.Options, "", "--compact") // still shown once
	if _, ok := p.Recall(plan); ok {
		t.Fatal("help was remembered for the executable the prompt named")
	}
	if _, ok := recall(t, cachingProber(e)); ok {
		t.Fatal("help was remembered for an executable nobody approved")
	}
}

func TestDisabledProbeCacheTouchesNothing(t *testing.T) {
	for name, settings := range map[string]func(e testEnv) ProbeSettings{
		"disabled":     func(e testEnv) ProbeSettings { return ProbeSettings{CacheDir: e.cacheDir, CacheEnabled: false} },
		"relative dir": func(testEnv) ProbeSettings { return ProbeSettings{CacheDir: "cache", CacheEnabled: true} },
	} {
		t.Run(name, func(t *testing.T) {
			e := isolate(t)
			t.Chdir(e.root)
			s := writeSentinel(t, e.bin, "reporter", reporterHelp)
			approve(t, s, NewProber(settings(e)))
			if _, ok := recall(t, NewProber(settings(e))); ok {
				t.Fatal("help was recalled with the cache off")
			}
			for _, dir := range []string{e.cacheDir, filepath.Join(e.root, "cache")} {
				if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("%s exists: %v", dir, err)
				}
			}
		})
	}
}

func TestCorruptRememberedHelpIsIgnoredWithAWarning(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	approve(t, s, cachingProber(e))
	names := probeEntries(t, e)
	if len(names) != 1 {
		t.Fatalf("entries = %q", names)
	}
	writeFile(t, filepath.Join(e.cacheDir, "probes", names[0]), []byte("{not json"))
	p := cachingProber(e)
	plan, err := p.Plan("reporter", nil)
	if err != nil {
		t.Fatal(err)
	}
	acq, ok := p.Recall(plan)
	if ok || len(acq.Warnings) != 1 || acq.Warnings[0].Kind != WarningCacheUnreadable {
		t.Fatalf("recall = %v, warnings %v", ok, acq.Warnings)
	}
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestHelpNamesAShorterChainIsRememberedUnderIt: a probe of a longer
// chain whose help names a shorter one documents that shorter command,
// and is also remembered under the words that were probed, so the next
// run settles them as operands instead of offering the same probe
// again.
func TestHelpNamesAShorterChainIsRememberedUnderIt(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	approve(t, s, cachingProber(e), "log.txt")
	acq, ok := recall(t, cachingProber(e))
	if !ok || acq.Document.Label != "reporter log.txt --help" {
		t.Fatalf("recalled %v %q, want the help under the root", ok, acq.Document.Label)
	}
	if _, ok := recall(t, cachingProber(e), "log.txt"); !ok {
		t.Fatal("help that names only reporter was not remembered under the probed words")
	}
}
