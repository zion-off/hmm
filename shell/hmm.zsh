# hmm.zsh: opt-in Zsh widgets for hmm.
#
# Source this file from an interactive Zsh to register two ZLE widgets in
# the active (main) keymap:
#
#   hmm-pick     Ctrl+X then o (^Xo)  Pick flags for the command at the
#                                     cursor and insert them there.
#   hmm-explain  Ctrl+X then x (^Xx)  Explain the current line. Never
#                                     inserts text.
#
# `hmm init zsh` prints this file, so to use the widgets in every shell,
# add `eval "$(hmm init zsh)"` to ~/.zshrc. Sourcing never edits startup
# files.
#
# Changing the keys:
#
#   1. Set zsh.pick_key and zsh.explain_key in
#      $XDG_CONFIG_HOME/hmm/config.toml (bindkey notation; an empty
#      string leaves that widget unbound), then source this file again.
#      Re-sourcing removes the keys it bound earlier that still point at
#      hmm's widgets before binding the configured ones.
#   2. Or rebind after sourcing, for example:
#        bindkey -r '^Xo'; bindkey '^T' hmm-pick
#
# hmm is looked up in PATH each time a widget runs. If it is missing or
# `hmm widget --bindings` fails when this file is sourced, the default
# keys are bound so the widgets can report the problem.

# _hmm_bound maps each key this file bound to the widget it bound it to,
# so that re-sourcing can remove exactly those bindings.
typeset -gA _hmm_bound

# _hmm_resolve sets REPLY to the hmm executable found by searching PATH
# now, ignoring aliases, functions and the command hash table. It
# returns 1 when PATH holds no executable hmm.
_hmm_resolve() {
  emulate -L zsh
  local dir
  for dir in $path; do
    REPLY=${dir:-.}/hmm
    [[ -f $REPLY && -x $REPLY ]] && return 0
  done
  REPLY=
  return 1
}

# _hmm_line_is_empty succeeds when the edit buffer holds no command.
_hmm_line_is_empty() {
  emulate -L zsh
  [[ -z ${BUFFER//[[:space:]]/} ]]
}

# _hmm_declines_shell_defined shows a message and succeeds when the
# line's command word is a shell alias or function. hmm reads external
# commands only, and a shell definition can change what the line runs,
# so the widgets leave such lines alone. Aliases are looked up by the
# word as typed, because quoting any part of it, as in \grep, stops
# alias expansion; functions by the word with its quotes removed,
# because quoting does not stop a function call. The word is shown as
# text and never expanded.
_hmm_declines_shell_defined() {
  emulate -L zsh
  local word=${${(z)BUFFER}[1]} kind
  if (( ${+aliases[$word]} || ${+galiases[$word]} )); then
    kind=alias
  elif (( ${+functions[${(Q)word}]} )); then
    kind=function
  else
    return 1
  fi
  zle -M "hmm: $word is a shell $kind; hmm works with external commands"
}

# _hmm_run runs the hmm executable $1 as `hmm widget "${@:2}"` with
# LBUFFER, NUL, RBUFFER, NUL on its stdin. It sets REPLY to the exact
# bytes hmm wrote on stdout and hmm_err to the first line of its stderr,
# and returns hmm's exit status. Splitting the line in Zsh keeps
# character offsets out of the protocol.
#
# Callers decide whether to invalidate the screen first. Zsh's bracketed
# paste mode is restored after: hmm's terminal handling turns it off, and
# it must be on again before the user edits on.
_hmm_run() {
  emulate -L zsh
  setopt local_traps
  local exe=$1 captured errfile
  shift
  REPLY=
  hmm_err=
  # An interrupt must end only hmm, never the widget or the edited line.
  trap ':' INT
  errfile=$(mktemp 2>/dev/null) || errfile=
  if [[ -n $errfile ]]; then
    captured=$(
      printf '%s\0%s\0' "$LBUFFER" "$RBUFFER" | "$exe" widget "$@" 2>"$errfile"
      print -rn -- $'\n'$?
    )
    hmm_err=$(head -n 1 -- "$errfile" 2>/dev/null)
    command rm -f -- "$errfile"
  else
    # No transient file is available: stderr stays on the terminal.
    captured=$(
      printf '%s\0%s\0' "$LBUFFER" "$RBUFFER" | "$exe" widget "$@"
      print -rn -- $'\n'$?
    )
  fi
  # Without the status line hmm did not finish normally.
  [[ $captured == *$'\n'<-> ]] || { _hmm_restore_paste; return 1 }
  REPLY=${captured%$'\n'*}
  _hmm_restore_paste
  return ${captured##*$'\n'}
}

# _hmm_restore_paste re-enables Zsh's bracketed paste mode, which hmm's
# terminal handling leaves off.
_hmm_restore_paste() {
  if [[ -n ${zle_bracketed_paste[1]:-} ]]; then
    print -rn -- "$zle_bracketed_paste[1]" >/dev/tty
  fi
}

# _hmm_insert puts $2 into LBUFFER, $1 bytes left of the cursor, and
# leaves the cursor on the text it was on. Subscripts count bytes
# whatever the locale, to match the count hmm sends. It fails without
# editing when the count is longer than the text left of the cursor.
_hmm_insert() {
  emulate -L zsh
  setopt no_multibyte
  local back=$1 insertion=$2 tail
  (( back <= ${#LBUFFER} )) || return 1
  if (( back > 0 )); then
    tail=${LBUFFER[-back,-1]}
    LBUFFER=${LBUFFER[1,-back-1]}$insertion$tail
  else
    LBUFFER+=$insertion
  fi
}

# hmm-pick inserts the flags chosen in hmm's picker at the cursor.
hmm-pick() {
  emulate -L zsh
  local out insertion message
  if _hmm_line_is_empty; then
    zle -M 'hmm: type a command first, then press the key again'
    return 0
  fi
  _hmm_declines_shell_defined && return 0
  if ! _hmm_resolve; then
    zle reset-prompt
    zle -M 'hmm: command not found in PATH'
    return 0
  fi
  # The live run draws the edited line in place while the picker is open
  # and leaves the screen as it found it, so the display stays valid. It
  # exits 75 before drawing anything when the terminal can't report the
  # cursor; then the screen is invalidated so hmm draws below the line.
  local exe=$REPLY rc
  _hmm_run "$exe" --live
  rc=$?
  if (( rc == 75 )); then
    zle -I
    _hmm_run "$exe"
    rc=$?
  fi
  # Apply only a successful result: nonempty single-line text followed
  # by exactly one newline. Anything else leaves the line untouched.
  if (( rc == 0 )); then
    out=$REPLY
    insertion=${out%$'\n'}
    # An insertion that belongs left of the cursor, before the first
    # operand, is preceded by the bytes to step back and a 0x1f.
    local back=0
    if [[ $insertion == <->$'\x1f'* ]]; then
      back=${insertion%%$'\x1f'*}
      insertion=${insertion#*$'\x1f'}
    fi
    if [[ $out == *$'\n' && -n $insertion && $insertion != *[$'\n\0']* ]] \
      && _hmm_insert $back "$insertion"; then
      :
    else
      message='hmm: ignored malformed widget output'
    fi
  else
    [[ -n $hmm_err ]] && message="hmm: ${hmm_err#hmm: }"
  fi
  zle reset-prompt
  [[ -z $message ]] || zle -M "$message"
  return 0
}

# hmm-explain opens hmm's read-only explanation of the current line. It
# ignores everything hmm writes on stdout and never edits the line.
hmm-explain() {
  emulate -L zsh
  if _hmm_line_is_empty; then
    zle -M 'hmm: type a command first, then press the key again'
    return 0
  fi
  _hmm_declines_shell_defined && return 0
  if ! _hmm_resolve; then
    zle reset-prompt
    zle -M 'hmm: command not found in PATH'
    return 0
  fi
  # The live run marks the selected part under the line itself and
  # leaves the screen as it found it, so the display stays valid. It
  # exits 75 before drawing anything when the terminal can't report the
  # cursor or the line takes more than one row; then the screen is
  # invalidated so hmm draws below the line and repeats it.
  local exe=$REPLY
  _hmm_run "$exe" --explain --live
  if (( $? == 75 )); then
    zle -I
    _hmm_run "$exe" --explain
  fi
  zle reset-prompt
  [[ -z $hmm_err ]] || zle -M "hmm: ${hmm_err#hmm: }"
  return 0
}

zle -N hmm-pick
zle -N hmm-explain

# Bind the keys reported by `hmm widget --bindings`, or the defaults when
# hmm is missing, fails or prints anything but two NUL-terminated fields.
() {
  emulate -L zsh
  local key out captured pick='^Xo' explain='^Xx'
  local -a fields
  # Remove earlier bindings that still point at hmm's widgets.
  for key in ${(k)_hmm_bound}; do
    out=$(bindkey -M main -- "$key")
    if [[ ${out##* } == "${_hmm_bound[$key]}" ]]; then
      bindkey -M main -r -- "$key"
    fi
  done
  _hmm_bound=()
  if _hmm_resolve; then
    captured=$("$REPLY" widget --bindings </dev/null; print -rn -- $'\n'$?)
    out=${captured%$'\n'*}
    fields=("${(@ps:\0:)out}")
    if [[ ${captured##*$'\n'} == 0 && ${#fields} == 3 && -z ${fields[3]} ]]; then
      pick=${fields[1]}
      explain=${fields[2]}
    fi
  fi
  if [[ -n $pick ]]; then
    bindkey -M main -- "$pick" hmm-pick
    _hmm_bound[$pick]=hmm-pick
  fi
  if [[ -n $explain ]]; then
    bindkey -M main -- "$explain" hmm-explain
    _hmm_bound[$explain]=hmm-explain
  fi
}
