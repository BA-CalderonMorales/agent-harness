# Warm the local model first. See docs/demo.md.
Output docs/demo-tui.gif
Set FontSize 18
Set FontFamily "JetBrainsMono Nerd Font"
Set Theme "Catppuccin Mocha"
Set Width 1240
Set Height 784
Set Padding 22
Set Margin 34
Set MarginFill "scripts/demo/sky.png"
Set BorderRadius 14
Set WindowBar Colorful
Set Framerate 15
Set Shell bash

Hide
Type@1ms "./scripts/demo/demo-boot-live.sh"
Enter
Sleep 2s
Show
Sleep 1.8s
Type "p"
Sleep 1.5s
Enter
Sleep 1.1s
Up
Sleep 1.2s
Down
Sleep 1.6s
Enter
Sleep 1s
Type@38ms "Read convert.go and explain what it does in one sentence."
Sleep 400ms
Enter
Sleep 6s
Type "a"
Sleep 5s
Type@38ms "What does it return for 20 C? Just the answer."
Sleep 350ms
Enter
Sleep 3.5s
Escape
Sleep 400ms
Type "?"
Sleep 2s
Escape
Sleep 400ms
Type "1"
Sleep 2s
