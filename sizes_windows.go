package main

import "unsafe"

// The sizes Windows expects. A wrong one doesn't compile.
var (
	_ [48 - unsafe.Sizeof(winMsg{})]byte
	_ [unsafe.Sizeof(winMsg{}) - 48]byte
	_ [80 - unsafe.Sizeof(wndClass{})]byte
	_ [unsafe.Sizeof(wndClass{}) - 80]byte
	_ [976 - unsafe.Sizeof(notifyIcon{})]byte
	_ [unsafe.Sizeof(notifyIcon{}) - 976]byte
	_ [40 - unsafe.Sizeof(monInfo{})]byte
	_ [unsafe.Sizeof(monInfo{}) - 40]byte
)
