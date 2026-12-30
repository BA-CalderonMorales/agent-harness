# Warm the local model first: ./scripts/demo/demo-boot-live.sh setup --test
# See docs/guides/demo.md.
Output docs/demo-tui.gif
Set FontSize 16
Set FontFamily "JetBrainsMono Nerd Font"
Set Theme "Catppuccin Mocha"
Set Width 1320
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
Sleep 1.8s
Show
Sleep 1.8s
Type "M"
Sleep 1.6s
Down
Sleep 0.7s
Up
Sleep 0.7s
Type@60ms "dflash"
Sleep 0.9s
Enter
Sleep 0.8s
Type "2"
Sleep 0.7s
Type@38ms "Read convert.py and explain what it does in one sentence."
Sleep 350ms
Enter
Sleep 6s
Type@38ms "What does it return for 20 C? Plain text, one line: math = answer."
Sleep 350ms
Enter
Sleep 5.5s
Escape
Sleep 0.4s
Type "3"
Sleep 1.8s
Type "5"
Sleep 1.8s
Type "6"
Sleep 1.8s
Type "2"
Sleep 2.2s
