Output explain.gif

Set Shell "zsh"
Set FontSize 44
Set Width 2120
Set Height 880
Set Padding 36
Set Theme { "name": "Jellybeans", "black": "#929292", "red": "#e27373", "green": "#94b979", "yellow": "#ffba7b", "blue": "#97bedc", "magenta": "#e1c0fa", "cyan": "#00988e", "white": "#dedede", "brightBlack": "#bdbdbd", "brightRed": "#ffa1a1", "brightGreen": "#bddeab", "brightYellow": "#ffdca0", "brightBlue": "#b1d8f6", "brightMagenta": "#fbdaff", "brightCyan": "#1ab2a8", "brightWhite": "#ffffff", "background": "#161616", "foreground": "#e8e8d3", "selection": "#404040", "cursor": "#e8e8d3" }
Set TypingSpeed 60ms

Hide
Type "exec env HOME=$HMM_DEMO_HOME PATH=$HMM_DEMO_BIN:$PATH ZDOTDIR=$PWD zsh -d" Enter
Sleep 1s
Type "clear" Enter
Sleep 500ms
Show

Type@28ms "rsync -avz --progress --exclude=node_modules src/ backup/"
Sleep 450ms
Ctrl+X
Type "x"
Sleep 950ms
Up
Sleep 450ms
Up
Sleep 800ms
Up
Sleep 1600ms
Up
Sleep 1400ms
Up
Sleep 1500ms
Up
Sleep 1100ms
Up
Sleep 1200ms
Escape
Sleep 700ms
