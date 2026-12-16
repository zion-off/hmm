package main

import (
	"fmt"

	"hmm/internal/compose"
	linectx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/picker"
	"hmm/internal/zsh"
)

// renderSelection is the picker's render path for Zsh: it composes sel
// against doc and renders the result with the Zsh renderer. Standalone
// mode yields the command prefix; widget mode yields the text inserted
// at the resolved boundary. Composition failures pass through as
// *compose.Error so the picker can explain them in place.
func renderSelection(mode picker.Mode, doc domain.Document, res *linectx.Resolved, sel domain.Selection) (string, error) {
	switch mode {
	case picker.ModeWidget:
		if res == nil {
			return "", fmt.Errorf("%w: widget mode needs the resolved line", picker.ErrSession)
		}
		ins, err := compose.Widget(*res, doc, sel)
		if err != nil {
			return "", err
		}
		return zsh.RenderInsertion(res.BoundaryLine(), ins), nil
	case picker.ModeStandalone:
		ins, err := compose.Standalone(linectx.GrammarFor(sel.Command), doc, sel)
		if err != nil {
			return "", err
		}
		return zsh.RenderStandalone(sel.Command, ins), nil
	default:
		return "", fmt.Errorf("%w: unknown mode %d", picker.ErrSession, mode)
	}
}
