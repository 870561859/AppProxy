package ui

import "unsafe"

func enableDPIAwareness() {
	if proc := user32.NewProc("SetProcessDpiAwarenessContext"); proc.Find() == nil {
		if ok, _, _ := proc.Call(^uintptr(3)); ok != 0 { // PER_MONITOR_AWARE_V2 (-4)
			return
		}
	}
	// A manifest may already have established process awareness. Set thread
	// awareness as well, before creating any windows, on supported systems.
	if proc := user32.NewProc("SetThreadDpiAwarenessContext"); proc.Find() == nil {
		if previous, _, _ := proc.Call(^uintptr(3)); previous != 0 {
			return
		}
	}
	user32.NewProc("SetProcessDPIAware").Call()
}

func (a *app) rescale(dpi float64) {
	if dpi <= 0 || dpi == a.dpi {
		return
	}
	a.dpi = dpi
	oldFonts := []uintptr{a.font, a.titleFont, a.theme.headingFont, a.theme.metricFont, a.theme.smallFont, a.theme.logFont}
	a.font = makeFont(15, false, dpi)
	a.titleFont = makeFont(20, true, dpi)
	a.theme.createFonts(dpi)
	controls := []uintptr{a.title, a.subtitle, a.pageTitle, a.pageDescription, a.emptyTitle, a.emptyDescription, a.chooseProcess, a.settingsNote, a.endpoint, a.status, a.elevate, a.processTitle, a.search, a.viewMode, a.viewTree, a.refresh, a.tree, a.selection, a.addPID, a.temporary, a.proxyTitle, a.proxyLabel, a.proxy, a.userLabel, a.user, a.passwordLabel, a.password, a.bypass, a.tlsName, a.ruleTitle, a.rulesList, a.ruleDetail, a.browse, a.remove, a.diagnose, a.reconnect, a.start, a.stop, a.diagnostics, a.logTitle, a.logBox}
	controls = append(controls, a.nav[:]...)
	for _, handle := range controls {
		if handle != 0 {
			send.Call(handle, wmSetFont, a.font, 0)
		}
	}
	for _, h := range []uintptr{a.title, a.pageTitle} {
		if h != 0 {
			send.Call(h, wmSetFont, a.titleFont, 0)
		}
	}
	for _, h := range []uintptr{a.emptyTitle, a.proxyTitle, a.ruleTitle, a.logTitle} {
		if h != 0 {
			send.Call(h, wmSetFont, a.theme.headingFont, 0)
		}
	}
	for _, h := range a.metricLabels {
		if h != 0 {
			send.Call(h, wmSetFont, a.theme.smallFont, 0)
		}
	}
	for _, h := range a.metricNotes {
		if h != 0 {
			send.Call(h, wmSetFont, a.theme.smallFont, 0)
		}
	}
	for _, h := range a.metricValues {
		if h != 0 {
			send.Call(h, wmSetFont, a.theme.metricFont, 0)
		}
	}
	if a.processTitle != 0 {
		send.Call(a.processTitle, wmSetFont, a.theme.smallFont, 0)
	}
	if a.logBox != 0 {
		send.Call(a.logBox, wmSetFont, a.theme.logFont, 0)
	}
	if a.tree != 0 {
		send.Call(a.tree, 0x111B, uintptr(a.px(34)), 0)
	}
	if a.rulesList != 0 {
		send.Call(a.rulesList, 0x01A0, 0, uintptr(a.px(82)))
	}
	for _, font := range oldFonts {
		if font != 0 {
			gdi.NewProc("DeleteObject").Call(font)
		}
	}
}

func (a *app) dpiChanged(wparam, lparam uintptr) {
	a.rescale(float64(wparam&0xffff) / 96)
	if lparam != 0 {
		bounds := (*rect)(unsafe.Pointer(lparam))
		user32.NewProc("SetWindowPos").Call(a.window, 0, uintptr(bounds.Left), uintptr(bounds.Top), uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), 0x0014)
	}
	a.layout()
}
