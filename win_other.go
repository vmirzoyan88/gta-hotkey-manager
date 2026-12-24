//go:build !windows

package main

import "os"

func message(s string)            { println(s) }
func firstInstance() bool         { return true }
func drives() []string            { return nil }
func runningGame() string         { return string(read(os.Getenv("HKM_RUNNING"))) }
func openFolder(string)           {}
func openWindow(url string) error { println(url); return nil }
func cleanWindow()                {}
