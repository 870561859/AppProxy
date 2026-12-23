package ui

import (
	"unsafe"
)

var (
	colorBackground = rgb(242, 245, 250)
	colorCard       = rgb(255, 255, 255)
	colorHeader     = rgb(22, 33, 56)
	colorText       = rgb(29, 43, 65)
	colorMuted      = rgb(94, 111, 135)
	colorLine       = rgb(218, 226, 237)
	colorAccent     = rgb(55, 88, 220)
	colorActive     = rgb(16, 147, 98)
	colorAmber      = rgb(189, 121, 23)
	colorError      = rgb(191, 63, 75)
	colorLog        = rgb(247, 249, 252)
)

type desktopTheme struct {
	cardBrush, headerBrush, logBrush            uintptr
	statusBrush                                 [4]uintptr
	headingFont, metricFont, smallFont, logFont uintptr
	header, status                              rect
	panels                                      []rect
}

type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

type drawItemStruct struct {
	ControlType, ID, ItemID, Action, State uint32
	Window, DC                             uintptr
	Bounds                                 rect
	ItemData                               uintptr
}

func solidBrush(color uintptr) uintptr {
	h, _, _ := gdi.NewProc("CreateSolidBrush").Call(color)
	return h
}

func (a *app) initTheme() {
	t := &a.theme
	t.cardBrush = solidBrush(colorCard)
	t.headerBrush = solidBrush(colorHeader)
	t.logBrush = solidBrush(colorLog)
	for i, c := range []uintptr{rgb(59, 73, 98), colorActive, colorAmber, colorError} {
		t.statusBrush[i] = solidBrush(c)
	}
	t.headingFont = makeFont(17, true, a.dpi)
	t.metricFont = makeFont(26, true, a.dpi)
	t.smallFont = makeFont(14, false, a.dpi)
	t.logFont = makeFont(14, false, a.dpi)
}

func stateColor(state trayState) uintptr {
	return []uintptr{rgb(59, 73, 98), colorActive, colorAmber, colorError}[state]
}

func (a *app) releaseTheme() {
	t := &a.theme
	for _, h := range append([]uintptr{t.cardBrush, t.headerBrush, t.logBrush, t.headingFont, t.metricFont, t.smallFont, t.logFont}, t.statusBrush[:]...) {
		if h != 0 {
			gdi.NewProc("DeleteObject").Call(h)
		}
	}
}

func fill(dc uintptr, bounds rect, brush uintptr) {
	user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&bounds)), brush)
}

func rounded(dc uintptr, bounds rect, radius int, fillColor, lineColor uintptr) {
	brush := solidBrush(fillColor)
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, 1, lineColor)
	oldBrush, _, _ := gdi.NewProc("SelectObject").Call(dc, brush)
	oldPen, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	gdi.NewProc("RoundRect").Call(dc, uintptr(bounds.Left), uintptr(bounds.Top), uintptr(bounds.Right), uintptr(bounds.Bottom), uintptr(radius), uintptr(radius))
	gdi.NewProc("SelectObject").Call(dc, oldPen)
	gdi.NewProc("SelectObject").Call(dc, oldBrush)
	gdi.NewProc("DeleteObject").Call(pen)
	gdi.NewProc("DeleteObject").Call(brush)
}

func (a *app) physicalRect(x, y, width, height int) rect {
	return rect{int32(a.px(x)), int32(a.px(y)), int32(a.px(x + width)), int32(a.px(y + height))}
}

func (a *app) paint() {
	var ps paintStruct
	dc, _, _ := user32.NewProc("BeginPaint").Call(a.window, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer user32.NewProc("EndPaint").Call(a.window, uintptr(unsafe.Pointer(&ps)))
	var bounds rect
	user32.NewProc("GetClientRect").Call(a.window, uintptr(unsafe.Pointer(&bounds)))
	fill(dc, bounds, a.brush)
	fill(dc, a.theme.header, a.theme.headerBrush)
	for _, panel := range a.theme.panels {
		rounded(dc, panel, a.px(17), colorCard, colorLine)
	}
	c := stateColor(a.tray.state)
	rounded(dc, a.theme.status, a.px(18), c, c)
}

func (a *app) colorControl(dc, handle uintptr) uintptr {
	textColor, bg, brush := colorText, colorCard, a.theme.cardBrush
	switch handle {
	case a.title, a.subtitle, a.logo:
		textColor, bg, brush = rgb(245, 248, 255), colorHeader, a.theme.headerBrush
		if handle == a.subtitle {
			textColor = rgb(177, 192, 216)
		}
	case a.status:
		textColor = rgb(255, 255, 255)
		bg = stateColor(a.tray.state)
		brush = a.theme.statusBrush[a.tray.state]
	case a.logBox:
		textColor, bg, brush = colorText, colorLog, a.theme.logBrush
	case a.selection, a.ruleDetail, a.proxyLabel, a.userLabel, a.passwordLabel, a.diagnostics:
		textColor = colorMuted
	default:
		for _, h := range a.metricLabels {
			if h == handle {
				textColor = colorMuted
				break
			}
		}
	}
	gdi.NewProc("SetTextColor").Call(dc, textColor)
	gdi.NewProc("SetBkColor").Call(dc, bg)
	if handle == a.logBox {
		gdi.NewProc("SetBkMode").Call(dc, 2)
	} else {
		gdi.NewProc("SetBkMode").Call(dc, 1)
	}
	return brush
}

func (a *app) drawButton(d *drawItemStruct) bool {
	if d.ControlType != 4 {
		return false
	}
	bg, border, text, outer := colorCard, colorLine, colorText, a.theme.cardBrush
	pressed, disabled := d.State&1 != 0, d.State&4 != 0
	if d.ID == idStart || d.ID == idStop || d.ID == idElevate {
		outer = a.theme.headerBrush
		bg, border, text = rgb(44, 59, 85), rgb(77, 93, 122), rgb(235, 240, 251)
		if d.ID == idStart && !disabled {
			bg, border, text = colorAccent, colorAccent, rgb(255, 255, 255)
		}
		if d.ID == idStop && !disabled {
			bg, border, text = rgb(196, 68, 76), rgb(196, 68, 76), rgb(255, 255, 255)
		}
		if disabled {
			bg, border, text = rgb(35, 49, 73), rgb(57, 71, 96), rgb(125, 140, 163)
		}
	} else {
		if d.ID == idAddPID && !disabled {
			bg, border, text = rgb(229, 235, 255), rgb(190, 204, 251), colorAccent
		}
		if disabled {
			bg, border, text = rgb(245, 247, 250), rgb(229, 234, 241), rgb(150, 163, 181)
		}
	}
	if pressed && !disabled {
		bg = rgb(210, 221, 242)
		text = colorText
	}
	fill(d.DC, d.Bounds, outer)
	r := d.Bounds
	r.Left++
	r.Top++
	r.Right--
	r.Bottom--
	rounded(d.DC, r, a.px(10), bg, border)
	old, _, _ := gdi.NewProc("SelectObject").Call(d.DC, a.font)
	gdi.NewProc("SetBkMode").Call(d.DC, 1)
	gdi.NewProc("SetTextColor").Call(d.DC, text)
	label := getText(d.Window)
	user32.NewProc("DrawTextW").Call(d.DC, ptr(w(label)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20|0x800)
	gdi.NewProc("SelectObject").Call(d.DC, old)
	if d.State&0x10 != 0 && !disabled {
		focus := rect{r.Left + 3, r.Top + 3, r.Right - 3, r.Bottom - 3}
		user32.NewProc("DrawFocusRect").Call(d.DC, uintptr(unsafe.Pointer(&focus)))
	}
	return true
}
