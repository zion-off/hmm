package context

import (
	"strings"
	"testing"

	"hmm/internal/domain"
)

// sudoDoc is a small sudo document: -u takes a user, -i takes none.
func sudoDoc() *domain.Document {
	return &domain.Document{
		Command:  "sudo",
		Synopsis: "sudo [OPTION]... command",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-u"}, Spellings: []domain.Spelling{
				{Text: "-u", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-i"}, Spellings: []domain.Spelling{
				{Text: "-i", Arity: domain.ArityNone},
			}},
		},
	}
}

// docsOf answers each manual, named the way the walk asks for it, with
// the matching document.
func docsOf(docs map[string]*domain.Document) DocLookup {
	return func(name string, words []string) *domain.Document { return docs[ManualOf(name, words)] }
}

func mustResolveDocs(t *testing.T, line domain.Line, docs DocLookup) Resolved {
	t.Helper()
	res, r := Resolve(line, docs)
	if !r.OK() {
		t.Fatalf("Resolve(%q) rejected: %s", line.Text, r.Message)
	}
	return res
}

// TestSudoTargetsTheWrappedCommand covers the issue's example shape:
// sudo's own options stay with sudo, the wrapped command is the target,
// and an edit lands inside it.
func TestSudoTargetsTheWrappedCommand(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"sudo": sudoDoc(), "grep": grepDoc()})
	res := mustResolveDocs(t, atStage(`sudo -u deploy grep ▸TODO file`), docs)
	if res.Command != "grep" || !res.Editable || res.Boundary != 20 {
		t.Fatalf("target = %q, editable = %v, boundary = %d; want grep at 20", res.Command, res.Editable, res.Boundary)
	}
	if len(res.Existing) != 0 {
		t.Fatalf("existing = %+v; sudo's -u must not count as grep's", res.Existing)
	}
	if res.Target != 3 {
		t.Fatalf("target token = %d, want 3 (grep)", res.Target)
	}
	if r := res.Roles[1]; r.Kind != RoleFlag || r.Present != 0 || r.Owner != "sudo" {
		t.Fatalf("-u role = %+v; it belongs to sudo and says so", r)
	}
	if p := res.Roles[1].Flags[res.Roles[1].Present]; p.Spelling != "-u" {
		t.Fatalf("-u's flags hold %q, want -u", p.Spelling)
	}
	if r := res.Roles[2]; r.Kind != RoleFlagValue || r.Label != "Value for -u" || r.Owner != "sudo" {
		t.Fatalf("deploy role = %+v; want sudo's value for -u", r)
	}
	if r := res.Roles[4]; r.Kind != RoleOperand || r.Label != "Pattern to search for" {
		t.Fatalf("TODO role = %+v; want grep's pattern operand", r)
	}
}

// TestSudoWrappedFindEditsAtTheEnd: the find grammar keeps working
// behind sudo.
func TestSudoWrappedFindEditsAtTheEnd(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"sudo": sudoDoc(), "find": findDoc()})
	res := mustResolveDocs(t, atStage(`sudo -u deploy find .▸`), docs)
	if res.Command != "find" || !res.Editable {
		t.Fatalf("target = %q, editable = %v; want find editable at the end", res.Command, res.Editable)
	}
	if want := len(`sudo -u deploy find .`); res.Boundary != want {
		t.Fatalf("boundary = %d, want %d", res.Boundary, want)
	}
}

// TestSudoWithoutAWrappedCommandIsReadOnly: the wrapper itself is never
// the edit target.
func TestSudoWithoutAWrappedCommandIsReadOnly(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"sudo": sudoDoc()})
	res := mustResolveDocs(t, atStage(`sudo -i▸`), docs)
	if res.Command != "sudo" || res.Editable {
		t.Fatalf("target = %q, editable = %v; want sudo read-only", res.Command, res.Editable)
	}
	if !strings.Contains(res.Reason, "wraps another command") {
		t.Fatalf("reason = %q", res.Reason)
	}
}

// TestSudoWithoutItsManualStaysReadOnly: without sudo's documentation
// the walk cannot tell where the wrapped command starts, so nothing is
// edited.
func TestSudoWithoutItsManualStaysReadOnly(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"grep": grepDoc()})
	res := mustResolveDocs(t, atStage(`sudo -u deploy grep x▸`), docs)
	if res.Command != "sudo" || res.Editable {
		t.Fatalf("target = %q, editable = %v; want sudo read-only without its manual", res.Command, res.Editable)
	}
}

// TestSudoCursorInsideTheWrapperIsRefused: an insertion never lands in
// the wrapper's own words.
func TestSudoCursorInsideTheWrapperIsRefused(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"sudo": sudoDoc(), "grep": grepDoc()})
	res := mustResolveDocs(t, atStage(`sudo ▸-u deploy grep x`), docs)
	if res.Editable {
		t.Fatalf("cursor inside sudo's options is editable; want refused (%s)", res.Reason)
	}
}
