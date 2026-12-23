package ui

import (
	_ "embed"
	"encoding/binary"
	"strings"
	"syscall"
	"unsafe"
)

//go:embed assets/app.ico
var appIconData []byte

//go:embed assets/tray-idle.ico
var idleIconData []byte

//go:embed assets/tray-active.ico
var activeIconData []byte

//go:embed assets/tray-busy.ico
var busyIconData []byte

//go:embed assets/tray-error.ico
var errorIconData []byte

const wmTray = 0x8001
const wmExplicitExit = 0x8002
const wmRestoreWindow = 0x8003

type trayState int

const (
	trayIdle trayState = iota
	trayRunning
	trayBusy
	trayFailed
)

type notifyIconData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

type trayController struct {
	appIcon, smallIcon      uintptr
	icons                   [4]uintptr
	owned                   []uintptr
	createdMessage          uint32
	ready, hidden, notified bool
	state                   trayState
}

// icoHandle selects an appropriately sized embedded ICO image and creates an
// HICON from the image resource bytes (including PNG-compressed ICO entries).
func icoHandle(data []byte, wanted int) uintptr {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	best, bestDiff := -1, 1<<30
	for i := 0; i < count && 6+(i+1)*16 <= len(data); i++ {
		r := data[6+i*16 : 6+(i+1)*16]
		width := int(r[0])
		if width == 0 {
			width = 256
		}
		diff := width - wanted
		if diff < 0 {
			diff = -diff + 1
		}
		if diff < bestDiff {
			best, bestDiff = i, diff
		}
	}
	if best < 0 {
		return 0
	}
	r := data[6+best*16 : 6+(best+1)*16]
	size, offset := int(binary.LittleEndian.Uint32(r[8:12])), int(binary.LittleEndian.Uint32(r[12:16]))
	if size < 1 || offset < 0 || offset > len(data) || size > len(data)-offset {
		return 0
	}
	raw := append([]byte(nil), data[offset:offset+size]...)
	h, _, _ := user32.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&raw[0])), uintptr(size), 1, 0x00030000, uintptr(wanted), uintptr(wanted), 0)
	return h
}

func (a *app) initIcons() {
	t := &a.tray
	t.appIcon = icoHandle(appIconData, a.px(32))
	t.smallIcon = icoHandle(appIconData, a.px(16))
	for _, icon := range []uintptr{t.appIcon, t.smallIcon} {
		if icon != 0 {
			t.owned = append(t.owned, icon)
		}
	}
	if t.appIcon == 0 {
		t.appIcon, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	}
	if t.smallIcon == 0 {
		t.smallIcon = t.appIcon
	}
	for i, data := range [][]byte{idleIconData, activeIconData, busyIconData, errorIconData} {
		t.icons[i] = icoHandle(data, a.px(20))
		if t.icons[i] == 0 {
			t.icons[i] = t.smallIcon
		} else {
			t.owned = append(t.owned, t.icons[i])
		}
	}
	message, _, _ := user32.NewProc("RegisterWindowMessageW").Call(ptr(w("TaskbarCreated")))
	t.createdMessage = uint32(message)
}

func copyWide(dst []uint16, value string) {
	encoded, err := syscall.UTF16FromString(value)
	if err != nil {
		return
	}
	copy(dst, encoded)
	dst[len(dst)-1] = 0
}

func (a *app) trayData() notifyIconData {
	t := &a.tray
	data := notifyIconData{Window: a.window, ID: 1, Flags: 1 | 2 | 4 | 0x80, Callback: wmTray, Icon: t.icons[t.state], Version: 4}
	data.Size = uint32(unsafe.Sizeof(data))
	copyWide(data.Tip[:], "AppProxy · "+a.stateText)
	return data
}

func (a *app) addTray() bool {
	data := a.trayData()
	ok, _, _ := shell.NewProc("Shell_NotifyIconW").Call(0, uintptr(unsafe.Pointer(&data)))
	a.tray.ready = ok != 0
	if a.tray.ready {
		shell.NewProc("Shell_NotifyIconW").Call(4, uintptr(unsafe.Pointer(&data)))
	}
	return a.tray.ready
}

func (a *app) updateTray() {
	state := trayStatus(a.starting, a.stopping, a.session != nil, a.stateText)
	a.tray.state = state
	if a.tray.ready {
		data := a.trayData()
		shell.NewProc("Shell_NotifyIconW").Call(1, uintptr(unsafe.Pointer(&data)))
	}
}

func trayStatus(starting, stopping, running bool, message string) trayState {
	if starting || stopping {
		return trayBusy
	}
	if running {
		return trayRunning
	}
	if strings.Contains(message, "失败") {
		return trayFailed
	}
	return trayIdle
}

func (a *app) removeTray() {
	if a.tray.ready {
		data := a.trayData()
		shell.NewProc("Shell_NotifyIconW").Call(2, uintptr(unsafe.Pointer(&data)))
		a.tray.ready = false
	}
}

func (a *app) releaseIcons() {
	for _, icon := range a.tray.owned {
		user32.NewProc("DestroyIcon").Call(icon)
	}
}

func (a *app) hideToTray() {
	if !a.tray.ready && !a.addTray() {
		a.requestExit()
		return
	}
	a.persist()
	a.tray.hidden = true
	user32.NewProc("ShowWindow").Call(a.window, 0)
	if !a.tray.notified {
		a.tray.notified = true
		data := a.trayData()
		data.Flags = 0x10
		data.InfoFlags = 1
		copyWide(data.InfoTitle[:], "AppProxy 已隐藏至托盘")
		copyWide(data.Info[:], "点击托盘图标即可恢复窗口。运行中的代理将继续工作。")
		shell.NewProc("Shell_NotifyIconW").Call(1, uintptr(unsafe.Pointer(&data)))
	}
}

func (a *app) restoreWindow() {
	if a.closing {
		return
	}
	a.tray.hidden = false
	user32.NewProc("ShowWindow").Call(a.window, 9)
	user32.NewProc("SetForegroundWindow").Call(a.window)
	a.refreshProcesses(true)
}

func (a *app) trayMenu() {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	add := func(id int, label string, enabled bool) {
		var flags uintptr
		if !enabled {
			flags = 1
		}
		user32.NewProc("AppendMenuW").Call(menu, flags, uintptr(id), ptr(w(label)))
	}
	add(301, "打开 AppProxy", true)
	user32.NewProc("AppendMenuW").Call(menu, 0x800, 0, 0)
	add(302, "启动代理", a.session == nil && !a.starting && !a.stopping && !a.closing)
	add(303, "停止代理", a.session != nil && !a.stopping && !a.closing)
	user32.NewProc("AppendMenuW").Call(menu, 0x800, 0, 0)
	add(304, "退出 AppProxy", !a.closing)
	var cursor point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&cursor)))
	user32.NewProc("SetForegroundWindow").Call(a.window)
	choice, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x100|0x2, uintptr(cursor.X), uintptr(cursor.Y), 0, a.window, 0)
	user32.NewProc("PostMessageW").Call(a.window, 0, 0, 0)
	switch choice {
	case 301:
		a.restoreWindow()
	case 302:
		if len(a.rules) == 0 {
			a.restoreWindow()
		}
		a.startProxy(false)
	case 303:
		a.stopProxy()
	case 304:
		a.requestExit()
	}
}

func (a *app) trayEvent(event uintptr) {
	switch uint16(event) {
	case 0x0202, 0x0203, 0x0400, 0x0401:
		a.restoreWindow()
	case 0x0205, 0x007B:
		a.trayMenu()
	}
}

func (a *app) requestExit() {
	if a.closing {
		return
	}
	a.closing = true
	a.persist()
	if a.cancel != nil {
		a.cancel()
	}
	if a.session != nil {
		a.stopProxy()
	}
	if !a.starting && a.session == nil {
		user32.NewProc("DestroyWindow").Call(a.window)
	}
}
