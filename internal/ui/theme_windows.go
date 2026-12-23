package ui

import (
	"fmt"
	"path/filepath"
	"unsafe"
)

var (
	colorBackground = rgb(255, 255, 255)
	colorCard       = rgb(255, 255, 255)
	colorHeader     = rgb(247, 248, 251)
	colorText       = rgb(24, 35, 56)
	colorMuted      = rgb(96, 111, 132)
	colorLine       = rgb(235, 237, 243)
	colorAccent     = rgb(104, 87, 224)
	colorActive     = rgb(16, 147, 98)
	colorAmber      = rgb(189, 121, 23)
	colorError      = rgb(191, 63, 75)
	colorLog        = rgb(247, 249, 252)
)

type desktopTheme struct {
	filter, search                              rect
	processHeader                               rect
	appIcons                                    map[string]uintptr
	inputs                                      []inputFrame
	cardBrush, headerBrush, logBrush            uintptr
	statusBrush                                 [4]uintptr
	headingFont, metricFont, smallFont, logFont uintptr
	header, status                              rect
	panels                                      []rect
}

type inputFrame struct {
	bounds rect
	window uintptr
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
	for i, c := range []uintptr{rgb(237, 239, 245), rgb(231, 246, 239), rgb(255, 245, 224), rgb(253, 235, 238)} {
		t.statusBrush[i] = solidBrush(c)
	}
	t.appIcons = make(map[string]uintptr)
	t.createFonts(a.dpi)
}

func (t *desktopTheme) createFonts(dpi float64) {
	t.headingFont = makeFont(16, true, dpi)
	t.metricFont = makeFont(24, true, dpi)
	t.smallFont = makeFont(14, false, dpi)
	t.logFont = makeFont(14, false, dpi)
}

func stateColor(state trayState) uintptr {
	return []uintptr{rgb(59, 73, 98), colorActive, colorAmber, colorError}[state]
}

func (a *app) releaseTheme() {
	t := &a.theme
	for _, icon := range t.appIcons {
		if icon != 0 {
			user32.NewProc("DestroyIcon").Call(icon)
		}
	}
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
		rounded(dc, panel, a.px(12), colorLog, colorLine)
	}
	if a.page == 0 {
		a.drawTrends(dc)
	}
	// A quiet accent line separates navigation from the workspace.
	lineBrush := solidBrush(colorLine)
	fill(dc, a.physicalRect(163, 0, 1, int(float64(bounds.Bottom)/a.dpi)), lineBrush)
	gdi.NewProc("DeleteObject").Call(lineBrush)
	focus, _, _ := user32.NewProc("GetFocus").Call()
	for _, input := range a.theme.inputs {
		border := rgb(220, 224, 233)
		if input.window == focus {
			border = colorAccent
		}
		rounded(dc, input.bounds, a.px(12), colorCard, border)
	}
	if a.theme.filter.Right != 0 {
		rounded(dc, a.theme.filter, a.px(12), colorLog, colorLog)
	}
	if a.theme.search.Right != 0 {
		a.drawSearchIcon(dc, a.theme.search)
	}
	if a.theme.processHeader.Right != 0 {
		a.drawProcessHeader(dc)
	}
	fill(dc, a.theme.status, a.theme.statusBrush[a.tray.state])
	if a.page == 0 && len(a.rules) == 0 {
		w, h := int(float64(bounds.Right)/a.dpi), int(float64(bounds.Bottom)/a.dpi)
		cx, cy := (164+w)/2, (302+h-108)/2-40
		rounded(dc, a.physicalRect(cx-30, cy-30, 60, 60), a.px(22), rgb(242, 239, 255), rgb(242, 239, 255))
		user32.NewProc("DrawIconEx").Call(dc, uintptr(a.px(cx-16)), uintptr(a.px(cy-16)), a.tray.appIcon, uintptr(a.px(32)), uintptr(a.px(32)), 0, 0, 3)
	}
}

func (a *app) colorControl(dc, handle uintptr) uintptr {
	textColor, bg, brush := colorText, colorCard, a.theme.cardBrush
	switch handle {
	case a.title, a.subtitle, a.logo:
		textColor, bg, brush = colorText, colorHeader, a.theme.headerBrush
		if handle == a.subtitle {
			textColor = colorMuted
		}
	case a.status:
		textColor = stateColor(a.tray.state)
		bg = []uintptr{rgb(237, 239, 245), rgb(231, 246, 239), rgb(255, 245, 224), rgb(253, 235, 238)}[a.tray.state]
		brush = a.theme.statusBrush[a.tray.state]
	case a.logBox:
		textColor, bg, brush = colorText, colorLog, a.theme.logBrush
	case a.processTitle, a.selection, a.ruleDetail, a.proxyLabel, a.userLabel, a.passwordLabel, a.diagnostics, a.pageDescription, a.emptyDescription, a.settingsNote, a.endpoint:
		textColor = colorMuted
	default:
		for _, h := range a.metricLabels {
			if h == handle {
				textColor = colorMuted
				bg, brush = colorLog, a.theme.logBrush
				break
			}
		}
	}
	for _, h := range a.metricValues {
		if h == handle {
			bg, brush = colorLog, a.theme.logBrush
			break
		}
	}
	for _, h := range a.metricNotes {
		if h == handle {
			textColor, bg, brush = colorMuted, colorLog, a.theme.logBrush
			break
		}
	}
	gdi.NewProc("SetTextColor").Call(dc, textColor)
	gdi.NewProc("SetBkColor").Call(dc, bg)
	gdi.NewProc("SetBkMode").Call(dc, 2)
	return brush
}

func (a *app) drawButton(d *drawItemStruct) bool {
	if d.ControlType == 2 && d.Window == a.rulesList {
		a.drawRule(d)
		return true
	}
	if d.ControlType != 4 {
		return false
	}
	bg, border, text, outer := colorCard, colorLine, colorText, a.theme.cardBrush
	if d.ID >= idNavApps && d.ID <= idNavLogs {
		bg, border, text, outer = colorHeader, colorHeader, colorMuted, a.theme.headerBrush
		if int(d.ID)-idNavApps == a.page {
			bg, border, text = rgb(236, 232, 253), rgb(236, 232, 253), colorAccent
		}
	}
	pressed, disabled := d.State&1 != 0, d.State&4 != 0
	if d.ID == idStart || d.ID == idStop || d.ID == idElevate {
		outer = a.theme.cardBrush
		if d.ID == idElevate {
			outer = a.theme.headerBrush
		}
		bg, border, text = colorCard, colorLine, colorText
		if d.ID == idStart && !disabled {
			bg, border, text = colorAccent, colorAccent, rgb(255, 255, 255)
		}
		if d.ID == idStop && !disabled {
			bg, border, text = rgb(196, 68, 76), rgb(196, 68, 76), rgb(255, 255, 255)
		}
		if disabled {
			bg, border, text = rgb(248, 249, 251), colorLine, rgb(156, 164, 178)
		}
		if d.ID == idElevate {
			bg, border, text = colorHeader, colorHeader, colorMuted
		}
	} else {
		if d.ID == idAddPID && !disabled {
			bg, border, text = colorAccent, colorAccent, rgb(255, 255, 255)
		}
		if d.ID == idChooseProcess && !disabled {
			bg, border, text = rgb(241, 238, 255), rgb(241, 238, 255), colorAccent
		}
		if disabled {
			bg, border, text = rgb(245, 247, 250), rgb(229, 234, 241), rgb(150, 163, 181)
		}
	}
	if pressed && !disabled {
		bg = rgb(210, 221, 242)
		text = colorText
	}
	if d.ID == idViewMode || d.ID == idViewTree {
		outer = a.theme.logBrush
		selected := (d.ID == idViewTree) == a.hierarchy
		bg, border, text = colorLog, colorLog, colorMuted
		if selected {
			bg, border, text = colorCard, colorLine, colorText
		}
	}
	if !disabled && !pressed && a.hotButton == d.Window {
		if d.ID == idStart || d.ID == idAddPID {
			bg, border = rgb(88, 71, 202), rgb(88, 71, 202)
		} else if d.ID != idStop {
			bg = rgb(239, 237, 251)
		}
	}
	if d.State&0x10 != 0 && d.State&0x200 == 0 && !disabled {
		border = colorAccent
	}
	fill(d.DC, d.Bounds, outer)
	r := d.Bounds
	r.Left++
	r.Top++
	r.Right--
	r.Bottom--
	rounded(d.DC, r, a.px(12), bg, border)
	old, _, _ := gdi.NewProc("SelectObject").Call(d.DC, a.font)
	gdi.NewProc("SetBkMode").Call(d.DC, 1)
	gdi.NewProc("SetTextColor").Call(d.DC, text)
	label := getText(d.Window)
	flags := uintptr(0x1 | 0x4 | 0x20 | 0x800)
	textRect := r
	if d.ID >= idNavApps && d.ID <= idNavLogs {
		a.drawNavigationIcon(d.DC, int(d.ID)-idNavApps, int(r.Left)+a.px(18), int(r.Top)+a.px(11), text)
		textRect.Left += int32(a.px(48))
		flags &^= 1
	}
	user32.NewProc("DrawTextW").Call(d.DC, ptr(w(label)), ^uintptr(0), uintptr(unsafe.Pointer(&textRect)), flags)
	gdi.NewProc("SelectObject").Call(d.DC, old)
	return true
}

func drawTextAt(dc uintptr, font uintptr, text string, bounds rect, c uintptr, flags uintptr) {
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, font)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, c)
	user32.NewProc("DrawTextW").Call(dc, ptr(w(text)), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), flags|0x20|0x8000)
	gdi.NewProc("SelectObject").Call(dc, old)
}

func (a *app) drawRule(d *drawItemStruct) {
	fill(d.DC, d.Bounds, a.theme.cardBrush)
	index := int(d.ItemID)
	if index < 0 || index >= len(a.rules) {
		return
	}
	r := a.rules[index]
	bounds := d.Bounds
	if d.State&1 != 0 {
		brush := solidBrush(rgb(238, 243, 255))
		fill(d.DC, bounds, brush)
		gdi.NewProc("DeleteObject").Call(brush)
	}
	left, top := int(bounds.Left), int(bounds.Top)
	rounded(d.DC, rect{bounds.Left + int32(a.px(12)), bounds.Top + int32(a.px(17)), bounds.Left + int32(a.px(58)), bounds.Top + int32(a.px(63))}, a.px(14), rgb(244, 246, 251), rgb(244, 246, 251))
	user32.NewProc("DrawIconEx").Call(d.DC, uintptr(left+a.px(19)), uintptr(top+a.px(24)), a.ruleIcon(r), uintptr(a.px(32)), uintptr(a.px(32)), 0, 0, 3)
	name, detail := filepath.Base(r.Path), r.Path
	if r.Path != "" {
		detail = a.permanentRuleStatus(r.Path)
	}
	badge, badgeBG, badgeColor := "长期规则", rgb(238, 234, 255), colorAccent
	if r.PID != 0 {
		name = r.Name
		detail = fmt.Sprintf("PID %d   ·   仅本次进程及其子进程", r.PID)
		badge, badgeBG, badgeColor = "临时规则", rgb(255, 246, 226), rgb(151, 104, 20)
	}
	badgeBounds := rect{bounds.Right - int32(a.px(94)), bounds.Top + int32(a.px(17)), bounds.Right - int32(a.px(14)), bounds.Top + int32(a.px(43))}
	rounded(d.DC, badgeBounds, a.px(10), badgeBG, badgeBG)
	drawTextAt(d.DC, a.theme.smallFont, badge, badgeBounds, badgeColor, 0x1|0x4)
	textBounds := rect{int32(left + a.px(74)), int32(top + a.px(14)), bounds.Right - int32(a.px(108)), int32(top + a.px(39))}
	drawTextAt(d.DC, a.theme.headingFont, name, textBounds, colorText, 0)
	textBounds.Top = int32(top + a.px(45))
	textBounds.Bottom = int32(top + a.px(69))
	textBounds.Right = bounds.Right - int32(a.px(20))
	drawTextAt(d.DC, a.theme.smallFont, detail, textBounds, colorMuted, 0)
	line := rect{bounds.Left + int32(a.px(60)), bounds.Bottom - 1, bounds.Right - int32(a.px(16)), bounds.Bottom}
	brush := solidBrush(colorLine)
	fill(d.DC, line, brush)
	gdi.NewProc("DeleteObject").Call(brush)
}
