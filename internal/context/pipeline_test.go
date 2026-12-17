package context

import (
	"strings"
	"testing"

	"hmm/internal/domain"
)

// atStage places the cursor where the ▸ marker stands, for lines whose
// literal pipes hide the | marker at() uses.
func atStage(s string) domain.Line {
	i := strings.Index(s, "▸")
	if i < 0 {
		return domain.Line{Text: s, Cursor: len(s)}
	}
	return domain.Line{Text: strings.Replace(s, "▸", "", 1), Cursor: i}
}

// headDoc is a small head document: -n takes a value and the synopsis
// shows leading options.
func headDoc() *domain.Document {
	return &domain.Document{
		Command:  "head",
		Synopsis: "head [OPTION]... [FILE]...",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-n"}, Spellings: []domain.Spelling{
				{Text: "-n", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
	}
}

// TestPipelineTargetsTheStageAtTheCursor covers the cursor picking the
// stage and the insertion landing inside it, never in another stage.
func TestPipelineTargetsTheStageAtTheCursor(t *testing.T) {
	// The cursor before TODO targets grep, and options go before the
	// first operand of that stage.
	res := mustResolve(t, atStage(`grep ▸TODO | head -20`), grepDoc())
	if res.Command != "grep" || !res.Editable || res.Boundary != 5 {
		t.Fatalf("target = %q, editable = %v, boundary = %d; want grep at 5", res.Command, res.Editable, res.Boundary)
	}

	// A cursor past the first operand still edits the same stage, at
	// the operand where options belong, so the insertion steps back.
	res = mustResolve(t, atStage(`grep TODO▸ | head -20`), grepDoc())
	if res.Command != "grep" || res.Boundary != 5 {
		t.Fatalf("target = %q, boundary = %d; want grep inserting before TODO", res.Command, res.Boundary)
	}
	if back := res.Line.Cursor - res.InsertionStart(); back != 4 {
		t.Fatalf("bytes left of the cursor = %d, want 4", back)
	}

	// At the end of the line the last stage is the target.
	res = mustResolve(t, atStage(`grep TODO | head -n 3▸`), headDoc())
	if res.Command != "head" {
		t.Fatalf("target = %q, want head", res.Command)
	}
	if want := len(`grep TODO | head -n 3`); res.Boundary != want {
		t.Fatalf("boundary = %d, want %d at the end of the line", res.Boundary, want)
	}
}

// TestPipelineInsertionStaysInsideTheTargetStage checks the insertion
// point never lands in another stage, including with non-ASCII text.
func TestPipelineInsertionStaysInsideTheTargetStage(t *testing.T) {
	line := `grep 'туды' x | head -n 3`
	res := mustResolve(t, atStage(line+`▸`), headDoc())
	if at := strings.Index(line, "head"); res.InsertionStart() < at {
		t.Fatalf("insertion at %d, want at or after head's first byte %d", res.InsertionStart(), at)
	}

	line = `grep ▸'туды' x | head -n 3`
	res = mustResolve(t, atStage(line), grepDoc())
	if pipe := strings.Index(`grep 'туды' x | head -n 3`, "|"); res.InsertionStart() >= pipe {
		t.Fatalf("insertion at %d, want before the first pipe at %d", res.InsertionStart(), pipe)
	}
}

// TestPipelineTokensAndRoles checks the line's tokens include the pipe
// with its own role, one role per token.
func TestPipelineTokensAndRoles(t *testing.T) {
	res := mustResolve(t, atStage(`grep -i TODO | head -20▸`), headDoc())
	if len(res.Line.Tokens) != 6 {
		t.Fatalf("tokens = %d, want 6: %+v", len(res.Line.Tokens), res.Line.Tokens)
	}
	pipe := res.Line.Tokens[3]
	if pipe.Text != "|" || res.Line.Text[pipe.Span.Start:pipe.Span.End] != "|" {
		t.Fatalf("token 3 = %+v, want the pipe operator", pipe)
	}
	if len(res.Roles) != len(res.Line.Tokens) {
		t.Fatalf("roles = %d, tokens = %d", len(res.Roles), len(res.Line.Tokens))
	}
	if r := res.Roles[3]; r.Kind != RolePipe || r.Token != 3 {
		t.Fatalf("role 3 = %+v, want a pipe at token 3", r)
	}
}

// TestPipelineBoundaryStaysInItsStage: a cursor right after the pipe
// still edits the left stage, and the insertion lands at the pipe,
// never past it into the next stage.
func TestPipelineBoundaryStaysInItsStage(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"ls": {
		Command:  "ls",
		Synopsis: "ls [OPTION]... [FILE]...",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-l"}, Spellings: []domain.Spelling{{Text: "-l", Arity: domain.ArityNone}}},
			{ID: domain.OptionID{Spelling: "-a"}, Spellings: []domain.Spelling{{Text: "-a", Arity: domain.ArityNone}}},
		},
	}})
	res := mustResolveDocs(t, atStage(`ls -l |▸ grep x`), docs)
	if !res.Editable {
		t.Fatalf("the left stage is not editable: %s", res.Reason)
	}
	if want := len(`ls -l `); res.Boundary != want {
		t.Fatalf("boundary = %d, want %d at the pipe, before the next stage", res.Boundary, want)
	}
	if res.Command != "ls" {
		t.Fatalf("command = %q, want ls", res.Command)
	}
}

// TestPipelineFindBeforeAPipeIsEditable: find in an earlier stage
// places its predicates at the stage's end, before the pipe.
func TestPipelineFindBeforeAPipeIsEditable(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{"find": findDoc()})
	res := mustResolveDocs(t, atStage(`find . -name x ▸| head`), docs)
	if !res.Editable {
		t.Fatalf("find before a pipe is not editable: %s", res.Reason)
	}
	if want := len(`find . -name x `); res.Boundary != want {
		t.Fatalf("boundary = %d, want %d before the pipe", res.Boundary, want)
	}
}

// TestSubcommandPositionClosesOnceTyped: with a subcommand word after
// the target, the picker does not list subcommands.
func TestSubcommandPositionClosesOnceTyped(t *testing.T) {
	res := mustResolveDocs(t, atStage(`git -C ▸src log --oneline`), chainDocs())
	if res.SubcommandPositionOpen() {
		t.Fatal("the position is open past a typed subcommand")
	}
	// The cursor on the subcommand's own word targets it, and its
	// position past its flags is open again.
	res = mustResolveDocs(t, atStage(`git -C src ▸log --oneline`), chainDocs())
	if res.Command != "git log" || !res.SubcommandPositionOpen() {
		t.Fatalf("command = %q, position open = %v, want git log with the position open", res.Command, res.SubcommandPositionOpen())
	}
}
