#!/bin/sh
# Builds hmm into the ignored .dev/ directory and opens an interactive Zsh
# that loads your ~/.zshrc, then the dev build and its widgets. Exit the
# shell to return to your own. Run from anywhere: scripts/dev.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
dev="$root/.dev"
mkdir -p "$dev/bin" "$dev/zdot"

go -C "$root" build -o "$dev/bin/hmm" ./cmd/hmm

# ZDOTDIR moves every startup file, so each one loads its usual twin.
cat > "$dev/zdot/.zshenv" <<ENV
[ -f "$HOME/.zshenv" ] && source "$HOME/.zshenv"
ENV

cat > "$dev/zdot/.zshrc" <<RC
[ -f "$HOME/.zshrc" ] && source "$HOME/.zshrc"
PATH="$dev/bin:\$PATH"
source "$root/shell/hmm.zsh"
RC

echo "dev hmm: $dev/bin/hmm (exit to leave)"
ZDOTDIR="$dev/zdot" exec zsh -i
