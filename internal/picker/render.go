package picker

import (
	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
)

// RenderFunc composes sel against doc and renders it for the target
// shell. It is the one path behind both the preview and the accepted
// result: in standalone mode it returns the command prefix; in widget
// mode it returns the text to insert at res.Boundary, with the separators
// the edit needs. res is set in widget mode and nil in standalone mode.
// A composition failure is a *compose.Error whose Message explains it in
// place. The entry point supplies the implementation for its shell.
type RenderFunc func(mode Mode, doc domain.Document, res *hmmctx.Resolved, sel domain.Selection) (string, error)

// editedLine splices a rendered insertion into the resolved line at its
// boundary: the full line the widget would leave in the editor.
func editedLine(res hmmctx.Resolved, insertion string) string {
	line := res.BoundaryLine()
	return line.Text[:line.Cursor] + insertion + line.Text[line.Cursor:]
}
