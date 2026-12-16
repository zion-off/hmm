Output explain.gif

Set Shell "zsh"
Set FontSize 18
Set Width 1100
Set Height 360
Set Padding 20
Set Theme { "name": "Jellybeans", "black": "#929292", "red": "#e27373", "green": "#94b979", "yellow": "#ffba7b", "blue": "#97bedc", "magenta": "#e1c0fa", "cyan": "#00988e", "white": "#dedede", "brightBlack": "#bdbdbd", "brightRed": "#ffa1a1", "brightGreen": "#bddeab", "brightYellow": "#ffdca0", "brightBlue": "#b1d8f6", "brightMagenta": "#fbdaff", "brightCyan": "#1ab2a8", "brightWhite": "#ffffff", "background": "#161616", "foreground": "#e8e8d3", "selection": "#404040", "cursor": "#e8e8d3" }
Set TypingSpeed 60ms

Hide
Type "exec env HOME=$HMM_DEMO_HOME PATH=$HMM_DEMO_BIN:$PATH ZDOTDIR=$PWD zsh -d" Enter
Sleep 1s
Type "clear" Enter
Sleep 500ms
Show

Type "grep -in TODO notes.txt"
Sleep 600ms
Ctrl+X
Type "x"
Sleep 1500ms
Up
Sleep 1s
Up
Sleep 1s
Up
Sleep 1s
Up
Sleep 2s
