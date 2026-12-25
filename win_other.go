//go:build !windows

package main

import (
	"image"
	"os"
)

func message(s string)            { println(s) }
func firstInstance() bool         { return true }
func drives() []string            { return nil }
func runningGame() string         { return string(read(os.Getenv("HKM_RUNNING"))) }
func openFolder(string)           {}
func openWindow(url string) error { println(url); return nil }
func cleanWindow()                {}

var fake struct {
	shown bool
	img   *image.RGBA
	key   Combo
	taken Combo
}

func startOverlay(toggle, open, quit func()) bool { return true }
func activeScreen() (x, y, w, h int)              { return 0, 0, 1920, 1080 }
func showOverlay(m *image.RGBA, x, y int) bool    { fake.shown, fake.img = true, m; return true }
func hideOverlay()                                { fake.shown = false }
func overlayVisible() bool                        { return fake.shown }
func setHotkey(c Combo) bool {
	if c == fake.taken && c != (Combo{}) {
		return false
	}
	fake.key = c
	return true
}
func stillHere()        {}
func stopOverlay()      {}
func wakeOther() bool   { return false }
func raiseWindow() bool { return false }
