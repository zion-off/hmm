// Package shell holds hmm's Zsh widgets. They are built into the binary,
// so `hmm init zsh` always prints the widgets that match it.
package shell

import _ "embed"

// Zsh is hmm.zsh, the Zsh widgets.
//
//go:embed hmm.zsh
var Zsh string
