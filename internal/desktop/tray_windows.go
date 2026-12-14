//go:build windows

package desktop

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	commandOpen = 1
	commandQuit = 2

	nimAdd    = 0
	nimDelete = 2

	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	mfString    = 0x0
	mfSeparator = 0x800

	tpmRightButton = 0x2
	tpmBottomAlign = 0x20

	wmApp           = 0x8000
	wmTray          = wmApp + 1
	wmCommand       = 0x111
	wmClose         = 0x10
	wmDestroy       = 0x2
	wmNull          = 0x0
	wmContextMenu   = 0x7b
	wmRButtonUp     = 0x205
	wmLButtonDblClk = 0x203

	idcArrow   = 32512
	trayIconID = 1
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procLoadIconW              = user32.NewProc("LoadIconW")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procCreateIcon             = user32.NewProc("CreateIcon")
	procDestroyIcon            = user32.NewProc("DestroyIcon")
	procUnregisterClassW       = user32.NewProc("UnregisterClassW")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
)

type point struct {
	x, y int32
}

type message struct {
	hwnd    windows.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   windows.Handle
	icon       windows.Handle
	cursor     windows.Handle
	background windows.Handle
	menuName   *uint16
	className  *uint16
	iconSmall  windows.Handle
}

// notifyIconData mirrors NOTIFYICONDATAW up to the fields this tray uses.
type notifyIconData struct {
	size        uint32
	hwnd        windows.Handle
	id          uint32
	flags       uint32
	callback    uint32
	icon        windows.Handle
	tip         [128]uint16
	state       uint32
	stateMask   uint32
	info        [256]uint16
	version     uint32
	infoTitle   [64]uint16
	infoFlags   uint32
	guid        windows.GUID
	balloonIcon windows.Handle
}

type tray struct {
	title          string
	actions        Actions
	hwnd           windows.Handle
	instance       windows.Handle
	className      *uint16
	icon           windows.Handle
	taskbarCreated uint32
	quitOnce       sync.Once
}

// run creates the notification-area icon and owns the calling thread's message
// loop. The server runs on another goroutine, so the Win32 window and its
// messages stay on this one OS thread.
func run(ctx context.Context, title string, actions Actions) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	t := &tray{title: title, actions: actions}
	if err := t.createWindow(); err != nil {
		return err
	}
	defer t.destroyWindow()
	if err := t.addIcon(); err != nil {
		return err
	}
	defer t.removeIcon()

	done := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-ctx.Done():
			t.postClose()
		case <-done:
		}
	}()
	defer func() {
		close(done)
		<-watchDone
	}()

	if err := t.loop(); err != nil {
		return err
	}
	if ctx.Err() == nil {
		// The window went away without Quit or an interrupt; still shut the
		// server down gracefully instead of leaving it running headless.
		t.requestQuit()
	}

	return nil
}

func (t *tray) createWindow() error {
	if err := windows.GetModuleHandleEx(2 /* GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT */, nil, &t.instance); err != nil {
		return fmt.Errorf("tray module handle: %w", err)
	}
	className, err := windows.UTF16PtrFromString("NexusScholarTray")
	if err != nil {
		return err
	}
	t.className = className
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	class := wndClassEx{
		wndProc:   syscall.NewCallback(t.wndProc),
		instance:  t.instance,
		cursor:    windows.Handle(cursor),
		className: className,
	}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return fmt.Errorf("register tray window class: %w", callErr)
	}
	hwnd, _, callErr := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), 0, 0,
		0, 0, 0, 0, 0, 0, uintptr(t.instance), 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("create tray window: %w", callErr)
	}
	t.hwnd = windows.Handle(hwnd)
	created, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	t.taskbarCreated = uint32(created)

	return nil
}

func (t *tray) destroyWindow() {
	if t.hwnd != 0 {
		procDestroyWindow.Call(uintptr(t.hwnd))
		t.hwnd = 0
	}
	if t.className != nil {
		procUnregisterClassW.Call(uintptr(unsafe.Pointer(t.className)), uintptr(t.instance))
	}
}

func (t *tray) iconData() notifyIconData {
	data := notifyIconData{
		hwnd:     t.hwnd,
		id:       trayIconID,
		flags:    nifMessage | nifIcon | nifTip,
		callback: wmTray,
		icon:     t.icon,
	}
	data.size = uint32(unsafe.Sizeof(data))
	copy(data.tip[:], windows.StringToUTF16(t.title))

	return data
}

func (t *tray) addIcon() error {
	if t.icon == 0 {
		icon, err := makeIcon()
		if err != nil {
			return err
		}
		t.icon = icon
	}
	data := t.iconData()
	if ok, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&data))); ok == 0 {
		procDestroyIcon.Call(uintptr(t.icon))
		t.icon = 0
		return fmt.Errorf("add notification-area icon: %w", callErr)
	}

	return nil
}

func (t *tray) removeIcon() {
	if t.hwnd != 0 {
		data := t.iconData()
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
	}
	if t.icon != 0 {
		procDestroyIcon.Call(uintptr(t.icon))
		t.icon = 0
	}
}

func (t *tray) loop() error {
	var msg message
	for {
		ret, _, callErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(ret) {
		case 0:
			return nil
		case -1:
			return fmt.Errorf("tray message loop: %w", callErr)
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *tray) wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if t.taskbarCreated != 0 && uint32(msg) == t.taskbarCreated {
		t.addIcon()
		return 0
	}
	switch uint32(msg) {
	case wmTray:
		switch uint32(lparam) {
		case wmLButtonDblClk:
			t.open()
		case wmRButtonUp, wmContextMenu:
			t.showMenu()
		}
		return 0
	case wmCommand:
		switch uint32(wparam & 0xffff) {
		case commandOpen:
			t.open()
		case commandQuit:
			t.quit()
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)

	return ret
}

func (t *tray) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	open, _ := windows.UTF16PtrFromString("Open Nexus Scholar")
	quit, _ := windows.UTF16PtrFromString("Quit")
	procAppendMenuW.Call(menu, mfString, commandOpen, uintptr(unsafe.Pointer(open)))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, commandQuit, uintptr(unsafe.Pointer(quit)))
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(uintptr(t.hwnd))
	procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign, uintptr(int(pt.x)), uintptr(int(pt.y)), 0, uintptr(t.hwnd), 0)
	procPostMessageW.Call(uintptr(t.hwnd), wmNull, 0, 0)
}

func (t *tray) open() {
	if t.actions.Open == nil {
		return
	}
	if err := t.actions.Open(); err != nil {
		fmt.Println("Nexus: could not open the UI:", err)
	}
}

func (t *tray) quit() {
	t.requestQuit()
	t.postClose()
}

func (t *tray) requestQuit() {
	t.quitOnce.Do(func() {
		if t.actions.Quit != nil {
			t.actions.Quit()
		}
	})
}

func (t *tray) postClose() {
	if t.hwnd != 0 {
		procPostMessageW.Call(uintptr(t.hwnd), wmClose, 0, 0)
	}
}
