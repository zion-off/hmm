#!/bin/sh
# Builds hmm into the ignored .dev/ directory and opens an interactive Zsh
# that loads your ~/.zshrc, then the dev build and its widgets. Exit the
# shell to return to your own. Run from anywhere: scripts/dev.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
dev="$root/.dev"
mkdir -p "$dev/bin" "$dev/zdot"

go build -o "$dev/bin/hmm" "$root/cmd/hmm"

cat > "$dev/zdot/.zshrc" <<RC
[ -f "$HOME/.zshrc" ] && source "$HOME/.zshrc"
PATH="$dev/bin:\$PATH"
source "$root/shell/hmm.zsh"
RC

echo "dev hmm: $dev/bin/hmm (exit to leave)"
ZDOTDIR="$dev/zdot" exec zsh -i
