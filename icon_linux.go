//go:build !android

package main

import _ "embed"

// GTK 3 can omit _NET_WM_ICON for the full-size artwork. WSLg needs
// this window property to display our taskbar icon over X11.
//
//go:embed build/linux/icon.png
var appIcon []byte
