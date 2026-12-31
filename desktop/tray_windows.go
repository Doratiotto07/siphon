//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayClassName  = "SiphonTrayHiddenWnd"
	trayWindowName = "SiphonTrayHiddenWnd"
	mutexName      = `Local\SiphonDesktopSingleInstance`

	wmDestroy      = 0x0002
	wmCommand      = 0x0111
	wmApp          = 0x8000
	wmTrayCallback = wmApp + 42
	wmWakeupShow   = wmApp + 43

	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010
	niifInfo   = 0x00000001

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfGrayed    = 0x00000001
	mfChecked   = 0x00000008

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	cmdOpen      = 1001
	cmdPauseAll  = 1002
	cmdResumeAll = 1003
	cmdAutostart = 1004
	cmdExit      = 1005
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procFindWindowW      = user32.NewProc("FindWindowW")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenuW      = user32.NewProc("AppendMenuW")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procLoadIconW        = user32.NewProc("LoadIconW")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procExtractIconW     = shell32.NewProc("ExtractIconW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeoutVersion  uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

type trayCallbacks struct {
	lang              string
	autostart         bool
	onShow            func()
	onPauseAll        func()
	onResumeAll       func()
	onToggleAutostart func()
	onQuit            func()
}

type systemTray struct {
	mu          sync.Mutex
	hwnd        uintptr
	hIcon       uintptr
	cb          trayCallbacks
	activeCount int
	speedBPS    float64
	lastTip     string
	done        chan struct{}
}

var activeTrayMu sync.Mutex
var activeTray *systemTray

func acquireSingleInstance() (func(), bool) {
	namePtr, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return func() {}, false
	}
	handle, err := windows.CreateMutex(nil, false, namePtr)
	if err == windows.ERROR_ALREADY_EXISTS {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
		return func() {}, true
	}
	if err != nil {
		return func() {}, false
	}
	return func() {
		_ = windows.CloseHandle(handle)
	}, false
}

func signalExistingInstance() {
	cls, _ := windows.UTF16PtrFromString(trayClassName)
	wnd, _ := windows.UTF16PtrFromString(trayWindowName)
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 FindWindowW requires UTF16 pointers
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(wnd)))
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmWakeupShow, 0, 0)
	}
}

func startSystemTray(cb trayCallbacks) *systemTray {
	t := &systemTray{
		cb:   cb,
		done: make(chan struct{}),
	}
	activeTrayMu.Lock()
	activeTray = t
	activeTrayMu.Unlock()

	go t.runLoop()
	return t
}

func (t *systemTray) runLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsPtr, _ := windows.UTF16PtrFromString(trayClassName)
	wndPtr, _ := windows.UTF16PtrFromString(trayWindowName)

	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 WNDCLASSEXW requires struct size
	wcSize := uint32(unsafe.Sizeof(wndClassExW{}))
	wc := wndClassExW{
		cbSize:        wcSize,
		lpfnWndProc:   syscall.NewCallback(trayWndProc),
		hInstance:     hInst,
		lpszClassName: clsPtr,
	}
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 RegisterClassExW requires struct pointer
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 CreateWindowExW requires class pointer
		uintptr(unsafe.Pointer(clsPtr)),
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 CreateWindowExW requires window name pointer
		uintptr(unsafe.Pointer(wndPtr)),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}

	hIcon := loadTrayIcon(hInst)
	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon = hIcon
	t.mu.Unlock()

	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 NOTIFYICONDATAW requires struct size
	nidSize := uint32(unsafe.Sizeof(notifyIconDataW{}))
	nid := notifyIconDataW{
		cbSize:           nidSize,
		hWnd:             hwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmTrayCallback,
		hIcon:            hIcon,
	}
	copyUTF16(nid.szTip[:], "Siphon - Media & Download Accelerator")
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 Shell_NotifyIconW requires struct pointer
	_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

	var m msg
	for {
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 GetMessageW requires MSG struct pointer
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 TranslateMessage requires MSG struct pointer
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 DispatchMessageW requires MSG struct pointer
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	del := notifyIconDataW{
		cbSize: nidSize,
		hWnd:   hwnd,
		uID:    1,
	}
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 Shell_NotifyIconW requires struct pointer
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&del)))
}

func loadTrayIcon(hInst uintptr) uintptr {
	if exe, err := os.Executable(); err == nil {
		exePtr, _ := windows.UTF16PtrFromString(exe)
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 ExtractIconW requires UTF16 path pointer
		hIcon, _, _ := procExtractIconW.Call(hInst, uintptr(unsafe.Pointer(exePtr)), 0)
		if hIcon > 1 {
			return hIcon
		}
	}
	// Fallback to IDI_APPLICATION (32512).
	hIcon, _, _ := procLoadIconW.Call(0, 32512)
	return hIcon
}

func (t *systemTray) updateStatus(activeCount int, speedBPS float64) {
	tip := "Siphon"
	if activeCount > 0 {
		tip = fmt.Sprintf("Siphon · %d ativo(s) · %.1f MB/s", activeCount, speedBPS/(1024*1024))
	}
	t.mu.Lock()
	t.activeCount = activeCount
	t.speedBPS = speedBPS
	hwnd := t.hwnd
	if hwnd == 0 || tip == t.lastTip {
		t.mu.Unlock()
		return
	}
	t.lastTip = tip
	t.mu.Unlock()
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 NOTIFYICONDATAW requires struct size
	nidSize := uint32(unsafe.Sizeof(notifyIconDataW{}))
	nid := notifyIconDataW{
		cbSize: nidSize,
		hWnd:   hwnd,
		uID:    1,
		uFlags: nifTip,
	}
	copyUTF16(nid.szTip[:], tip)
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 Shell_NotifyIconW requires struct pointer
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *systemTray) updateSettings(lang string, autostart bool) {
	t.mu.Lock()
	t.cb.lang = lang
	t.cb.autostart = autostart
	t.mu.Unlock()
}

func (t *systemTray) showBalloon(title, body string) {
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 NOTIFYICONDATAW requires struct size
	nidSize := uint32(unsafe.Sizeof(notifyIconDataW{}))
	nid := notifyIconDataW{
		cbSize:      nidSize,
		hWnd:        hwnd,
		uID:         1,
		uFlags:      nifInfo,
		dwInfoFlags: niifInfo,
	}
	copyUTF16(nid.szInfoTitle[:], title)
	copyUTF16(nid.szInfo[:], body)
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 Shell_NotifyIconW requires struct pointer
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *systemTray) stop() {
	t.mu.Lock()
	hwnd := t.hwnd
	t.hwnd = 0
	t.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmDestroy, 0, 0)
		<-t.done
	}
}

func (t *systemTray) showContextMenu() {
	t.mu.Lock()
	hwnd := t.hwnd
	lang := t.cb.lang
	autostart := t.cb.autostart
	active := t.activeCount
	speed := t.speedBPS
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}

	isEn := lang == "en"
	txt := func(pt, en string) string {
		if isEn {
			return en
		}
		return pt
	}

	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendItem := func(flags uint32, id uintptr, label string) {
		var p *uint16
		if label != "" {
			p, _ = windows.UTF16PtrFromString(label)
		}
		// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 AppendMenuW requires UTF16 string pointer
		_, _, _ = procAppendMenuW.Call(menu, uintptr(flags), id, uintptr(unsafe.Pointer(p)))
	}

	statusLabel := txt("Pronto em segundo plano", "Ready in background")
	if active > 0 {
		statusLabel = fmt.Sprintf(txt("%d ativo(s) · %.2f MB/s", "%d active · %.2f MB/s"), active, speed/(1024*1024))
	}

	appendItem(mfString, cmdOpen, txt("Abrir Siphon", "Open Siphon"))
	appendItem(mfString|mfGrayed, 0, statusLabel)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdPauseAll, txt("Pausar todos", "Pause all"))
	appendItem(mfString, cmdResumeAll, txt("Retomar todos", "Resume all"))
	appendItem(mfSeparator, 0, "")
	autoFlags := uint32(mfString)
	if autostart {
		autoFlags |= mfChecked
	}
	appendItem(autoFlags, cmdAutostart, txt("Iniciar com o Windows", "Start with Windows"))
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdExit, txt("Sair completamente", "Exit completely"))

	var pt point
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 GetCursorPos requires POINT struct pointer
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWnd.Call(hwnd)
	cmdID, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		hwnd,
		0,
	)

	switch uint32(cmdID) {
	case cmdOpen:
		if t.cb.onShow != nil {
			go t.cb.onShow()
		}
	case cmdPauseAll:
		if t.cb.onPauseAll != nil {
			go t.cb.onPauseAll()
		}
	case cmdResumeAll:
		if t.cb.onResumeAll != nil {
			go t.cb.onResumeAll()
		}
	case cmdAutostart:
		if t.cb.onToggleAutostart != nil {
			go t.cb.onToggleAutostart()
		}
	case cmdExit:
		if t.cb.onQuit != nil {
			go t.cb.onQuit()
		}
	}
}

func trayWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	activeTrayMu.Lock()
	t := activeTray
	activeTrayMu.Unlock()

	switch uMsg {
	case wmWakeupShow:
		if t != nil && t.cb.onShow != nil {
			go t.cb.onShow()
		}
		return 0
	case wmTrayCallback:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDblClk:
			if t != nil && t.cb.onShow != nil {
				go t.cb.onShow()
			}
		case wmRButtonUp:
			if t != nil {
				t.showContextMenu()
			}
		}
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return ret
}

func copyUTF16(dst []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}
