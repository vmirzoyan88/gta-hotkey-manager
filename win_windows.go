package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	profile  string
)

func message(s string) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(str16(s))), uintptr(unsafe.Pointer(str16(appName))), 0x40)
}

func firstInstance() bool {
	_, _, e := kernel32.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(str16("GTAHotkeyManager_Running"))))
	return e != syscall.ERROR_ALREADY_EXISTS
}

func drives() []string {
	n, _, _ := kernel32.NewProc("GetLogicalDrives").Call()
	var out []string
	for i := 0; i < 26; i++ {
		if n&(1<<i) != 0 {
			d := string(rune('A'+i)) + `:\`
			if t, _, _ := kernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(str16(d)))); t == 3 { // fixed disks only
				out = append(out, d)
			}
		}
	}
	return out
}

// runningGame gives the name of the game or launcher program that is running, or "".
func runningGame() string {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		n := syscall.UTF16ToString(e.ExeFile[:])
		switch strings.ToLower(n) {
		case "vodka.exe", "vodka-launcher.exe", "victory.exe", "larp.exe":
			return n
		}
	}
	return ""
}

func shellOpen(s string) error {
	r, _, _ := shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(str16("open"))), uintptr(unsafe.Pointer(str16(s))), 0, 0, 1)
	if r <= 32 {
		return errors.New("Windows couldn't open it")
	}
	return nil
}

func openFolder(d string) { shellOpen(d) }

// openWindow shows the page in a plain window of its own, with Edge (part of Windows) or Chrome.
func openWindow(url string) error {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		for _, p := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			x := filepath.Join(base, p)
			if base == "" || !exists(x) {
				continue
			}
			d, err := os.MkdirTemp("", "gta-hotkey-manager-")
			if err != nil {
				return err
			}
			c := exec.Command(x, "--app="+url, "--user-data-dir="+d, "--window-size=1280,900", "--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-extensions", "--disable-background-mode")
			if c.Start() == nil {
				if profile != "" { // the last window's folder
					go drop(profile)
				}
				profile = d
				go c.Wait()
				return nil
			}
			os.RemoveAll(d)
		}
	}
	return shellOpen(url)
}

func cleanWindow() {
	if profile != "" {
		drop(profile)
		profile = ""
	}
}

func drop(d string) {
	for i := 0; i < 10 && os.RemoveAll(d) != nil; i++ {
		time.Sleep(500 * time.Millisecond)
	}
}
