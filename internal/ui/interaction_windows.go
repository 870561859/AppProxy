package ui

import (
	"unsafe"
)

var buttonSubclass uintptr

func buttonInteraction(hwnd uintptr, msg uint32, wparam, lparam, id, data uintptr) uintptr {
	if a := active; a != nil {
		switch msg {
		case 0x0200: // WM_MOUSEMOVE
			if a.hotButton != hwnd {
				previous := a.hotButton
				a.hotButton = hwnd
				if previous != 0 {
					user32.NewProc("InvalidateRect").Call(previous, 0, 0)
				}
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				var tracking struct {
					Size, Flags uint32
					Window      uintptr
					HoverTime   uint32
				}
				tracking.Size, tracking.Flags, tracking.Window = uint32(unsafe.Sizeof(tracking)), 2, hwnd
				user32.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&tracking)))
			}
		case 0x02A3: // WM_MOUSELEAVE
			if a.hotButton == hwnd {
				a.hotButton = 0
			}
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		case 0x0082: // WM_NCDESTROY
			if a.hotButton == hwnd {
				a.hotButton = 0
			}
			comctl.NewProc("RemoveWindowSubclass").Call(hwnd, buttonSubclass, id)
		}
	}
	r, _, _ := comctl.NewProc("DefSubclassProc").Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}

func (a *app) drawSearchIcon(dc uintptr, bounds rect) {
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, uintptr(max(1, a.px(1))), colorMuted)
	oldPen, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	stock, _, _ := gdi.NewProc("GetStockObject").Call(5)
	oldBrush, _, _ := gdi.NewProc("SelectObject").Call(dc, stock)
	x, y := int(bounds.Left)+a.px(13), int(bounds.Top)+a.px(11)
	gdi.NewProc("Ellipse").Call(dc, uintptr(x), uintptr(y), uintptr(x+a.px(11)), uintptr(y+a.px(11)))
	gdi.NewProc("MoveToEx").Call(dc, uintptr(x+a.px(9)), uintptr(y+a.px(9)), 0)
	gdi.NewProc("LineTo").Call(dc, uintptr(x+a.px(15)), uintptr(y+a.px(15)))
	gdi.NewProc("SelectObject").Call(dc, oldPen)
	gdi.NewProc("SelectObject").Call(dc, oldBrush)
	gdi.NewProc("DeleteObject").Call(pen)
}
