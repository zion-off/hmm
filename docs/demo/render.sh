#!/bin/sh
# Renders the README GIFs. Needs vhs (https://github.com/charmbracelet/vhs),
# Go, Zsh and man. Run it from anywhere; it writes docs/demo/*.gif.
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/bin/hmm" "$root/cmd/hmm"
export HMM_DEMO_BIN="$work/bin"
export HMM_DEMO_HOME="$work/home"
mkdir -p "$HMM_DEMO_HOME"
cd "$root/docs/demo"
for tape in pick explain; do
  vhs "$tape.tape"
done
