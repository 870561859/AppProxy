package ui

import (
	"fmt"
	"syscall"
	"unsafe"

	"appproxy/internal/process"
)

func (a *app) ruleIcon(r rule) uintptr {
	key, path := r.Path, r.Path
	if r.PID != 0 {
		key = fmt.Sprintf("%d:%d", r.PID, r.Created)
	}
	if icon, ok := a.theme.appIcons[key]; ok {
		if icon != 0 {
			return icon
		}
		return a.tray.appIcon
	}
	if path == "" {
		created, resolved, err := process.Identify(r.PID, true)
		if err == nil && created == r.Created {
			path = resolved
		}
	}
	var info struct {
		Icon        uintptr
		Index       int32
		Attributes  uint32
		DisplayName [260]uint16
		TypeName    [80]uint16
	}
	if path != "" {
		name, _ := syscall.UTF16PtrFromString(path)
		shell.NewProc("SHGetFileInfoW").Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0x100)
	}
	a.theme.appIcons[key] = info.Icon
	if info.Icon != 0 {
		return info.Icon
	}
	return a.tray.appIcon
}

func (a *app) drawNavigationIcon(dc uintptr, kind, x, y int, c uintptr) {
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, uintptr(max(1, a.px(1))), c)
	oldPen, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	hollow, _, _ := gdi.NewProc("GetStockObject").Call(5)
	oldBrush, _, _ := gdi.NewProc("SelectObject").Call(dc, hollow)
	line := func(x1, y1, x2, y2 int) {
		gdi.NewProc("MoveToEx").Call(dc, uintptr(x+a.px(x1)), uintptr(y+a.px(y1)), 0)
		gdi.NewProc("LineTo").Call(dc, uintptr(x+a.px(x2)), uintptr(y+a.px(y2)))
	}
	box := func(x1, y1, x2, y2 int) {
		gdi.NewProc("Rectangle").Call(dc, uintptr(x+a.px(x1)), uintptr(y+a.px(y1)), uintptr(x+a.px(x2)), uintptr(y+a.px(y2)))
	}
	switch kind {
	case 0:
		box(0, 0, 6, 6)
		box(10, 0, 16, 6)
		box(0, 10, 6, 16)
		box(10, 10, 16, 16)
	case 1:
		box(0, 0, 16, 16)
		line(4, 5, 12, 5)
		line(4, 8, 12, 8)
		line(4, 11, 9, 11)
	case 2:
		line(0, 4, 16, 4)
		line(0, 12, 16, 12)
		box(4, 1, 8, 7)
		box(10, 9, 14, 15)
	case 3:
		box(1, 0, 15, 16)
		line(5, 5, 12, 5)
		line(5, 8, 12, 8)
		line(5, 11, 10, 11)
	}
	gdi.NewProc("SelectObject").Call(dc, oldPen)
	gdi.NewProc("SelectObject").Call(dc, oldBrush)
	gdi.NewProc("DeleteObject").Call(pen)
}
