#!/bin/sh
# Installs or updates the hmm CLI and sets up your shell.
#   curl -fsSL https://raw.githubusercontent.com/zion-off/hmm/main/install.sh | sh
# Environment:
#   HMM_VERSION      Release tag to install, such as v0.1.0 (default the latest)
#   HMM_INSTALL_DIR  Install directory (default ~/.local/bin)
# Safe to re-run: it updates an older install and adds each shell line once.
set -u

REPO=${HMM_REPO_URL:-https://github.com/zion-off/hmm}
REPO=${REPO%/}
DIR=${HMM_INSTALL_DIR:-$HOME/.local/bin}

TMP=$(mktemp -d) && trap 'rm -rf "$TMP"' EXIT

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != dumb ]; then
  E=$(printf '\033')
  R="${E}[38;2;229;83;75m" G="${E}[38;2;63;185;80m" Y="${E}[38;2;249;167;62m" A="${E}[38;2;92;159;212m"
  M="${E}[90m" D="${E}[2m" B="${E}[1m" Z="${E}[0m" BADGE="${E}[48;2;38;75;150m${E}[38;2;255;255;255m${E}[1m"
else R="" G="" Y="" A="" M="" D="" B="" Z="" BADGE=""; fi

BAR="${M}│${Z}"

intro() { printf '\n  %s┌%s  %s hmm %s %s%s%s\n' "$M" "$Z" "$BADGE" "$Z" "$B" "$*" "$Z"; }
outro() { printf '  %s\n  %s└%s  %s%s%s\n\n' "$BAR" "$M" "$Z" "$1" "$2" "$Z"; }
hint() { printf '  %s     %s->%s %s%s%s\n' "$BAR" "$M" "$Z" "$D" "$1" "$Z"; }
ok() { printf '  %s  %s✔%s  %s\n' "$BAR" "$G" "$Z" "$*"; }
warn() { printf '  %s  %s▲%s  %s%s%s\n' "$BAR" "$Y" "$Z" "$Y" "$1" "$Z"; [ -n "${2:-}" ] && hint "$2"; return 0; }
title() { printf '  %s\n  %s●%s  %s%s%s\n' "$BAR" "$A" "$Z" "$B" "$*" "$Z"; }
die() {
  printf '  %s  %s■%s  %s%s%s\n' "$BAR" "$R" "$Z" "$R" "$1" "$Z"
  [ -n "${2:-}" ] && hint "$2"
  outro "$R" "Stopped. Fix the problem above and run this again."
  exit 1
}

# Spinner on the gutter for quiet commands; output is shown only on failure.
spin() {
  sp_t=$1; shift
  if [ ! -t 1 ] || [ -z "$G" ]; then "$@"; return; fi
  sp_out="$TMP/spin.out"
  "$@" >"$sp_out" 2>&1 &
  sp_pid=$!
  sp_i=0
  trap 'kill $sp_pid 2>/dev/null; printf "\r\033[K"; exit 130' INT
  while kill -0 "$sp_pid" 2>/dev/null; do
    case $((sp_i % 10)) in 0) f=⠋ ;; 1) f=⠙ ;; 2) f=⠹ ;; 3) f=⠸ ;; 4) f=⠼ ;; 5) f=⠴ ;; 6) f=⠦ ;; 7) f=⠧ ;; 8) f=⠇ ;; *) f=⠏ ;; esac
    printf '\r\033[K  %s  %s%s%s  %s%s…%s' "$BAR" "$A" "$f" "$Z" "$sp_t" "$M" "$Z"
    sp_i=$((sp_i + 1)); sleep 0.08
  done
  wait "$sp_pid"; sp_rc=$?
  trap - INT
  printf '\r\033[K'
  [ "$sp_rc" -ne 0 ] && sed "s/^/  $BAR     $D/; s/\$/$Z/" "$sp_out"
  return $sp_rc
}

have() { command -v "$1" >/dev/null 2>&1; }

# Paths under HOME are shown with ~.
short() {
  case $1 in
    "$HOME"/*) printf '%s/%s' '~' "${1#"$HOME"/}" ;;
    *) printf '%s' "$1" ;;
  esac
}

sha256() {
  if have sha256sum; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi
}

# The latest release page redirects to the page of its tag.
latest_tag() {
  curl -fsSLI -o /dev/null -w '%{url_effective}' "$REPO/releases/latest" >"$TMP/latest"
}

download() {
  curl -fsSL "$BASE/$ARCHIVE" -o "$TMP/$ARCHIVE" && curl -fsSL "$BASE/checksums.txt" -o "$TMP/checksums.txt"
}

intro "install"

# ---------- system ----------

title "Checking your system"

have curl || die "curl is missing" "install curl, then run this again"
have tar || die "tar is missing" "install tar, then run this again"

case $(uname -s) in
  Darwin) OS=darwin ;;
  Linux) OS=linux ;;
  *) die "hmm runs on macOS and Linux, not $(uname -s)" ;;
esac
case $(uname -m) in
  x86_64 | amd64) ARCH=amd64 ;;
  arm64 | aarch64) ARCH=arm64 ;;
  *) die "there is no hmm build for $(uname -m)" ;;
esac
ok "$OS $ARCH"

if [ -n "${HMM_VERSION:-}" ]; then
  TAG=$HMM_VERSION
  ok "release $TAG, from HMM_VERSION"
else
  spin "finding the latest release" latest_tag || die "could not reach $REPO/releases/latest" "check your connection, then run this again"
  TAG=$(sed 's|.*/||' "$TMP/latest")
  case $TAG in
    v*) ok "latest release $TAG" ;;
    *) die "no release found at $REPO/releases" ;;
  esac
fi
VERSION=${TAG#v}

# ---------- binary ----------

title "Installing hmm"

INSTALLED=$("$DIR/hmm" --version 2>/dev/null)
if [ "$INSTALLED" = "hmm $VERSION" ]; then
  ok "hmm $VERSION is already installed in $(short "$DIR")"
else
  ARCHIVE="hmm_${VERSION}_${OS}_${ARCH}.tar.gz"
  BASE="$REPO/releases/download/$TAG"
  spin "downloading $ARCHIVE" download || die "could not download $ARCHIVE" "check that $TAG has a build for $OS $ARCH at $REPO/releases"
  WANT=$(awk -v f="$ARCHIVE" '$2 == f { print $1 }' "$TMP/checksums.txt")
  [ -n "$WANT" ] || die "checksums.txt has no entry for $ARCHIVE"
  [ "$(sha256 "$TMP/$ARCHIVE")" = "$WANT" ] || die "checksum mismatch for $ARCHIVE" "nothing was installed; run this again, and report it if it keeps happening"
  ok "checksum verified"
  tar -xzf "$TMP/$ARCHIVE" -C "$TMP" hmm 2>/dev/null || die "$ARCHIVE does not contain hmm"
  mkdir -p "$DIR" || die "cannot create $(short "$DIR")" "set HMM_INSTALL_DIR to a directory you can write to"
  NEW=$(mktemp "$DIR/.hmm.XXXXXX") || die "cannot write to $(short "$DIR")" "set HMM_INSTALL_DIR to a directory you can write to"
  if ! { cp "$TMP/hmm" "$NEW" && chmod 755 "$NEW" && mv "$NEW" "$DIR/hmm"; }; then
    rm -f "$NEW"
    die "could not install $(short "$DIR")/hmm"
  fi
  if [ -n "$INSTALLED" ]; then
    ok "updated $(short "$DIR")/hmm from ${INSTALLED#hmm } to $VERSION"
  else
    ok "installed $(short "$DIR")/hmm $VERSION"
  fi
fi

# ---------- shell ----------

title "Setting up your shell"

SHELL_NAME=$(basename "${SHELL:-}")
case $SHELL_NAME in
  zsh) RC="${ZDOTDIR:-$HOME}/.zshrc" ;;
  bash) if [ -f "$HOME/.bashrc" ] || [ ! -f "$HOME/.bash_profile" ]; then RC="$HOME/.bashrc"; else RC="$HOME/.bash_profile"; fi ;;
  *) RC="" ;;
esac

PATH_LINE="export PATH=\"$DIR:\$PATH\""
# shellcheck disable=SC2016
WIDGET_LINE='eval "$(hmm init zsh)"'
ON_PATH=0
case ":$PATH:" in
  *":$DIR:"*) ON_PATH=1 ;;
esac

BLOCK=""
if [ "$ON_PATH" = 1 ]; then
  ok "$(short "$DIR") is on your PATH"
elif [ -z "$RC" ]; then
  warn "$(short "$DIR") is not on your PATH" "add it to your shell profile: $PATH_LINE"
elif grep -qsF "$PATH_LINE" "$RC"; then
  ok "$(short "$DIR") is on your PATH in $(short "$RC")"
else
  BLOCK=$PATH_LINE
  ok "added $(short "$DIR") to your PATH in $(short "$RC")"
fi

if [ "$SHELL_NAME" != zsh ]; then
  warn "the Ctrl+X widgets need Zsh" "in ${SHELL_NAME:-your shell}, run hmm <command>, such as hmm grep"
elif grep -qsF "$WIDGET_LINE" "$RC"; then
  ok "the Ctrl+X widgets are set up in $(short "$RC")"
else
  BLOCK="${BLOCK:+$BLOCK
}$WIDGET_LINE"
  ok "added the Ctrl+X widgets to $(short "$RC")"
fi

if [ -n "$BLOCK" ]; then
  printf '\n# hmm\n%s\n' "$BLOCK" >>"$RC" || die "could not write to $(short "$RC")"
  outro "$G" "Done. Restart your shell or run: exec ${SHELL_NAME}"
else
  outro "$G" "Done. hmm $VERSION is ready"
fi
