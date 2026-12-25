package main

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// One hidden window owns the Most Wanted hotkey, the icon near the clock and the overlay. It lives on a thread of its own,
// and never waits for the rest of the program: other parts send it messages.

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")

	pRegisterClass  = user32.NewProc("RegisterClassExW")
	pCreateWindow   = user32.NewProc("CreateWindowExW")
	pDefWindow      = user32.NewProc("DefWindowProcW")
	pGetMessage     = user32.NewProc("GetMessageW")
	pTranslate      = user32.NewProc("TranslateMessage")
	pDispatch       = user32.NewProc("DispatchMessageW")
	pSendMessage    = user32.NewProc("SendMessageW")
	pPostMessage    = user32.NewProc("PostMessageW")
	pFindWindow     = user32.NewProc("FindWindowW")
	pShowWindow     = user32.NewProc("ShowWindow")
	pSetWindowPos   = user32.NewProc("SetWindowPos")
	pSetForeground  = user32.NewProc("SetForegroundWindow")
	pGetForeground  = user32.NewProc("GetForegroundWindow")
	pIsIconic       = user32.NewProc("IsIconic")
	pMonitorFrom    = user32.NewProc("MonitorFromWindow")
	pMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	pRegisterHotKey = user32.NewProc("RegisterHotKey")
	pUnregHotKey    = user32.NewProc("UnregisterHotKey")
	pUpdateLayered  = user32.NewProc("UpdateLayeredWindow")
	pSetTimer       = user32.NewProc("SetTimer")
	pKillTimer      = user32.NewProc("KillTimer")
	pLoadImage      = user32.NewProc("LoadImageW")
	pRegisterMsg    = user32.NewProc("RegisterWindowMessageW")
	pCreateMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenu     = user32.NewProc("AppendMenuW")
	pTrackMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu    = user32.NewProc("DestroyMenu")
	pGetCursorPos   = user32.NewProc("GetCursorPos")
	pGetDC          = user32.NewProc("GetDC")
	pReleaseDC      = user32.NewProc("ReleaseDC")
	pAllowFront     = user32.NewProc("AllowSetForegroundWindow")
	pNotifyIcon     = shell32.NewProc("Shell_NotifyIconW")
	pModule         = kernel32.NewProc("GetModuleHandleW")
	pCreateDC       = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC       = gdi32.NewProc("DeleteDC")
	pCreateDIB      = gdi32.NewProc("CreateDIBSection")
	pSelect         = gdi32.NewProc("SelectObject")
	pDeleteObject   = gdi32.NewProc("DeleteObject")
)

const (
	overlayClass = "GTAVIHotkeyManagerOverlay"

	msgHotkey  = 0x8001 // set the hotkey: wParam is Ctrl, Alt and Shift, lParam the key
	msgShow    = 0x8002 // show the picture that was left in pic
	msgHide    = 0x8003
	msgTray    = 0x8004
	msgOpen    = 0x8005 // from a second start of the program
	msgBalloon = 0x8006
)

type (
	point  struct{ X, Y int32 }
	rect32 struct{ L, T, R, B int32 }
	winMsg struct {
		Hwnd    uintptr
		Message uint32
		W, L    uintptr
		Time    uint32
		Pt      point
		_       uint32
	}
	wndClass struct {
		Size, Style                        uint32
		Proc                               uintptr
		ClsExtra, WndExtra                 int32
		Instance, Icon, Cursor, Background uintptr
		Menu, Class                        *uint16
		IconSm                             uintptr
	}
	monInfo struct {
		Size          uint32
		Monitor, Work rect32
		Flags         uint32
	}
	bmpInfo struct {
		Size          uint32
		W, H          int32
		Planes, Bits  uint16
		Compress, Img uint32
		Xp, Yp        int32
		Used, Import  uint32
		_             uint32
	}
	notifyIcon struct {
		Size             uint32
		Hwnd             uintptr
		ID, Flags, Msg   uint32
		Icon             uintptr
		Tip              [128]uint16
		State, StateMask uint32
		Info             [256]uint16
		Version          uint32
		InfoTitle        [64]uint16
		InfoFlags        uint32
		Guid             [16]byte
		BalloonIcon      uintptr
	}
)

type picture struct {
	img  *image.RGBA
	x, y int
}

var ov struct {
	sync.Mutex
	pic picture // the picture to show next

	hwnd    uintptr
	icon    uintptr
	taskbar uint32
	visible bool // only the window's own thread changes it, under the lock
	toggle  func()
	open    func()
	quit    func()
}

func str16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// startOverlay makes the window. The three functions run on goroutines of their own.
func startOverlay(toggle, open, quit func()) bool {
	ov.toggle, ov.open, ov.quit = toggle, open, quit
	ready := make(chan bool)
	go func() {
		runtime.LockOSThread()
		inst, _, _ := pModule.Call(0)
		class := str16(overlayClass)
		wc := wndClass{Proc: syscall.NewCallback(overlayProc), Instance: inst, Class: class}
		wc.Size = uint32(unsafe.Sizeof(wc))
		pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
		t, _, _ := pRegisterMsg.Call(uintptr(unsafe.Pointer(str16("TaskbarCreated"))))
		ov.taskbar = uint32(t)
		ov.icon, _, _ = pLoadImage.Call(inst, 1, 1, 0, 0, 0x8040) // the program's icon, in its default size
		// layered, lets clicks through, on top, not in the taskbar, never takes the focus
		h, _, _ := pCreateWindow.Call(0x80000|0x20|0x8|0x80|0x8000000, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(str16("Most Wanted"))), 0x80000000, 0, 0, 1, 1, 0, 0, inst, 0)
		ov.hwnd = h
		ready <- h != 0
		if h == 0 {
			return
		}
		tray(0)
		var m winMsg
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			pTranslate.Call(uintptr(unsafe.Pointer(&m)))
			pDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	return <-ready
}

func overlayProc(h uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 0x0312: // WM_HOTKEY
		go ov.toggle()
		return 0
	case msgHotkey:
		pUnregHotKey.Call(h, 1)
		if l == 0 {
			return 1
		}
		mods := uintptr(0x4000) // no repeat while held down
		for ours, theirs := range map[uintptr]uintptr{modCtrl: 2, modAlt: 1, modShift: 4} {
			if w&ours != 0 {
				mods |= theirs
			}
		}
		r, _, _ := pRegisterHotKey.Call(h, 1, mods, l)
		return r
	case msgShow:
		return present(h)
	case msgHide:
		pKillTimer.Call(h, 1)
		pShowWindow.Call(h, 0)
		setVisible(false)
		return 1
	case 0x0113: // WM_TIMER: some games put themselves on top again
		pSetWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10)
		return 0
	case msgOpen:
		go ov.open()
		return 1
	case msgTray:
		switch l & 0xffff {
		case 0x0202: // left click
			go ov.open()
		case 0x0205:
			trayMenu(h)
		}
		return 0
	case msgBalloon:
		tray(1)
		return 0
	case 0x0084: // WM_NCHITTEST: nothing here can be clicked
		return ^uintptr(0)
	}
	if ov.taskbar != 0 && msg == ov.taskbar { // Explorer restarted
		tray(0)
		return 0
	}
	r, _, _ := pDefWindow.Call(h, uintptr(msg), w, l)
	return r
}

func setVisible(v bool) {
	ov.Lock()
	ov.visible = v
	ov.Unlock()
}

// present hands the picture to Windows and shows it without taking the focus from the game.
func present(h uintptr) uintptr {
	ov.Lock()
	p := ov.pic
	ov.pic.img = nil
	ov.Unlock()
	if p.img == nil {
		return 0
	}
	w, ht := p.img.Rect.Dx(), p.img.Rect.Dy()
	bi := bmpInfo{W: int32(w), H: int32(-ht), Planes: 1, Bits: 32}
	bi.Size = 40
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	dc, _, _ := pCreateDC.Call(screen)
	if dc == 0 {
		return 0
	}
	defer pDeleteDC.Call(dc)
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIB.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return 0
	}
	defer pDeleteObject.Call(bmp)
	dst := unsafe.Slice((*byte)(bits), w*ht*4)
	for i := 0; i < len(dst); i += 4 { // Windows wants blue first
		s := p.img.Pix[i : i+4 : i+4]
		dst[i], dst[i+1], dst[i+2], dst[i+3] = s[2], s[1], s[0], s[3]
	}
	old, _, _ := pSelect.Call(dc, bmp)
	defer pSelect.Call(dc, old)
	at, size, from := point{int32(p.x), int32(p.y)}, point{int32(w), int32(ht)}, point{}
	blend := uint32(0x01FF0000) // use the picture's own opacity
	r, _, _ := pUpdateLayered.Call(h, screen, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)), dc, uintptr(unsafe.Pointer(&from)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if r == 0 {
		return 0
	}
	pShowWindow.Call(h, 4)
	pSetWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10)
	pSetTimer.Call(h, 1, 500, 0)
	setVisible(true)
	return 1
}

// activeScreen gives the position and size of the screen the active window is on.
func activeScreen() (x, y, w, h int) {
	f, _, _ := pGetForeground.Call()
	m, _, _ := pMonitorFrom.Call(f, 2) // the nearest one
	var mi monInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return 0, 0, 1920, 1080
	}
	c := mi.Monitor
	return int(c.L), int(c.T), int(c.R - c.L), int(c.B - c.T)
}

func showOverlay(img *image.RGBA, x, y int) bool {
	ov.Lock()
	ov.pic = picture{img, x, y}
	ov.Unlock()
	r, _, _ := pSendMessage.Call(ov.hwnd, msgShow, 0, 0)
	return r == 1
}

func hideOverlay() { pSendMessage.Call(ov.hwnd, msgHide, 0, 0) }

func overlayVisible() bool {
	ov.Lock()
	defer ov.Unlock()
	return ov.visible
}

// setHotkey asks Windows for the hotkey. False means another program already has it.
func setHotkey(c Combo) bool {
	r, _, _ := pSendMessage.Call(ov.hwnd, msgHotkey, uintptr(c.Mods), uintptr(c.VK))
	return r != 0
}

// tray puts the icon near the clock (0), says that the program is still there (1), or takes the icon away (2).
func tray(do int) {
	n := notifyIcon{Hwnd: ov.hwnd, ID: 1, Flags: 1 | 2 | 4, Msg: msgTray, Icon: ov.icon}
	n.Size = uint32(unsafe.Sizeof(n))
	copy(n.Tip[:], syscall.StringToUTF16(appName))
	if do == 1 {
		n.Flags |= 0x10
		copy(n.Info[:], syscall.StringToUTF16("Your Most Wanted hotkey keeps working. Right-click this icon to quit."))
		copy(n.InfoTitle[:], syscall.StringToUTF16(appName+" is still running"))
	}
	pNotifyIcon.Call(uintptr(do), uintptr(unsafe.Pointer(&n)))
}

func trayMenu(h uintptr) {
	m, _, _ := pCreateMenu.Call()
	if m == 0 {
		return
	}
	defer pDestroyMenu.Call(m)
	for i, s := range []string{"Open", "Show or hide Most Wanted", "Quit"} {
		pAppendMenu.Call(m, 0, uintptr(i+1), uintptr(unsafe.Pointer(str16(s))))
	}
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pSetForeground.Call(h) // or the menu wouldn't close when something else is clicked
	r, _, _ := pTrackMenu.Call(m, 0x100|0x80|0x2, uintptr(p.X), uintptr(p.Y), 0, h, 0)
	pPostMessage.Call(h, 0, 0, 0)
	switch r {
	case 1:
		go ov.open()
	case 2:
		go ov.toggle()
	case 3:
		go ov.quit()
	}
}

func stillHere() { pPostMessage.Call(ov.hwnd, msgBalloon, 0, 0) }

func stopOverlay() {
	if ov.hwnd != 0 {
		hideOverlay()
		setHotkey(Combo{})
		tray(2)
	}
}

// wakeOther tells the copy of the program that is already running to open its window.
func wakeOther() bool {
	for range 20 { // it may still be starting
		if h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(str16(overlayClass))), 0); h != 0 {
			pAllowFront.Call(^uintptr(0))
			r, _, _ := pSendMessage.Call(h, msgOpen, 0, 0)
			return r == 1
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// raiseWindow brings the program's open window to the front.
func raiseWindow() bool {
	h, _, _ := pFindWindow.Call(0, uintptr(unsafe.Pointer(str16(appName))))
	if h == 0 {
		return false
	}
	if r, _, _ := pIsIconic.Call(h); r != 0 {
		pShowWindow.Call(h, 9)
	}
	pSetForeground.Call(h)
	return true
}
