#!/bin/sh
# Installs or updates the hmm CLI.
#   curl -fsSL https://raw.githubusercontent.com/zion-off/hmm/main/install.sh | sh
# Environment:
#   HMM_VERSION      Release tag to install, such as v0.1.0 (default the latest)
#   HMM_INSTALL_DIR  Install directory (default ~/.local/bin)
set -eu

repo="${HMM_REPO_URL:-https://github.com/zion-off/hmm}"
repo="${repo%/}"
dir="${HMM_INSTALL_DIR:-$HOME/.local/bin}"

die() {
  echo "install: $*" >&2
  exit 1
}

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v tar >/dev/null 2>&1 || die "tar is required"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "hmm runs on macOS and Linux, not $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) die "no hmm build for $(uname -m)" ;;
esac

# The latest release page redirects to the page of its tag.
if [ -n "${HMM_VERSION:-}" ]; then
  tag="$HMM_VERSION"
else
  latest="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$repo/releases/latest")" || die "cannot reach $repo/releases/latest"
  tag="${latest##*/}"
  case "$tag" in
    v*) ;;
    *) die "no release found at $repo/releases" ;;
  esac
fi
version="${tag#v}"

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d ' ' -f 1
  else
    shasum -a 256 "$1" | cut -d ' ' -f 1
  fi
}

installed="$("$dir/hmm" --version 2>/dev/null || true)"
if [ "$installed" = "hmm $version" ]; then
  echo "hmm $version is already installed in $dir"
else
  archive="hmm_${version}_${os}_${arch}.tar.gz"
  base="$repo/releases/download/$tag"
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL "$base/$archive" -o "$tmp/$archive" || die "download from $base/$archive failed"
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" || die "download from $base/checksums.txt failed"
  want="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
  [ -n "$want" ] || die "checksums.txt has no entry for $archive"
  [ "$(sha256 "$tmp/$archive")" = "$want" ] || die "checksum mismatch for $archive"
  tar -xzf "$tmp/$archive" -C "$tmp" hmm || die "$archive does not contain hmm"
  mkdir -p "$dir"
  new="$(mktemp "$dir/.hmm.XXXXXX")"
  cp "$tmp/hmm" "$new"
  chmod 755 "$new"
  mv "$new" "$dir/hmm"
  if [ -n "$installed" ]; then
    echo "Updated $dir/hmm from ${installed#hmm } to $version"
  else
    echo "Installed $dir/hmm $version"
  fi
fi

shell="$(basename "${SHELL:-}")"
case "$shell" in
  zsh) rc="${ZDOTDIR:-$HOME}/.zshrc" ;;
  bash) if [ -f "$HOME/.bashrc" ] || [ ! -f "$HOME/.bash_profile" ]; then rc="$HOME/.bashrc"; else rc="$HOME/.bash_profile"; fi ;;
  *) rc="" ;;
esac

path_line="export PATH=\"$dir:\$PATH\""
# shellcheck disable=SC2016
widget_line='eval "$(hmm init zsh)"'
on_path=false
case ":$PATH:" in
  *":$dir:"*) on_path=true ;;
esac

if [ -z "$rc" ]; then
  [ "$on_path" = true ] || echo "Add $dir to your PATH:  $path_line"
  echo "The Ctrl+X widgets need Zsh; run hmm <command>, such as hmm grep"
  exit 0
fi

block=""
added=""
if [ "$on_path" = false ] && ! grep -qsF "$path_line" "$rc"; then
  block="$path_line"
  added="$dir to PATH"
fi
if [ "$shell" = zsh ] && ! grep -qsF "$widget_line" "$rc"; then
  block="${block:+$block
}$widget_line"
  added="${added:+$added and }the Ctrl+X widgets"
fi

if [ -n "$block" ]; then
  printf '\n# hmm\n%s\n' "$block" >>"$rc"
  echo "Added $added in $rc; restart your shell or run: . $rc"
elif [ "$shell" = zsh ] || [ "$on_path" = false ]; then
  echo "hmm is already set up in $rc"
fi
[ "$shell" = zsh ] || echo "The Ctrl+X widgets need Zsh; run hmm <command>, such as hmm grep"
