package picker

import (
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"hmm/internal/compose"
	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/zsh"
)

// testRender is the render path the entry point wires in production:
// composition followed by the Zsh renderer. Picker tests construct
// sessions directly, so they supply it themselves.
func testRender(mode Mode, doc domain.Document, res *hmmctx.Resolved, sel domain.Selection) (string, error) {
	switch mode {
	case ModeWidget:
		ins, err := compose.Widget(*res, doc, sel)
		if err != nil {
			return "", err
		}
		return zsh.RenderInsertion(res.BoundaryLine(), ins), nil
	case ModeStandalone:
		ins, err := compose.Standalone(hmmctx.GrammarFor(sel.Command), doc, sel)
		if err != nil {
			return "", err
		}
		return zsh.RenderStandalone(sel.Command, ins), nil
	default:
		return "", fmt.Errorf("%w: unknown mode %d", ErrSession, mode)
	}
}

// The preview and the accepted result both come from the session's
// render function, whatever shell it renders for.
func TestPreviewAndAcceptanceUseTheSessionRender(t *testing.T) {
	doc := grepDoc()
	s := standalone(&doc)
	calls := 0
	s.Render = func(_ Mode, _ domain.Document, _ *hmmctx.Resolved, sel domain.Selection) (string, error) {
		calls++
		return fmt.Sprintf("rendered %s with %d item(s)", sel.Command, len(sel.Items)), nil
	}
	m := testModel(t, s)
	m = drive(t, m, tab)
	mustContain(t, view(m), "on accept: rendered grep with 1 item(s)")
	m = drive(t, m, enter)
	if res := m.result(); res.Outcome != OutcomeAccepted || res.Text != "rendered grep with 1 item(s)" {
		t.Fatalf("result = %+v, want the session render's text", res)
	}
	if calls == 0 {
		t.Fatal("the session render was never called")
	}
}

// The picker's production code takes its shell renderer from the
// session; it never imports a shell adapter itself.
func TestProductionCodeImportsNoShellRenderer(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "hmm/internal/zsh" {
				t.Errorf("%s imports %q", name, path)
			}
		}
	}
}
