package ui

import "unsafe"

func show(handle uintptr, visible bool) {
	var command uintptr
	if visible {
		command = 5
	}
	user32.NewProc("ShowWindow").Call(handle, command)
}

func (a *app) layout() {
	if a.tree == 0 || a.window == 0 {
		return
	}
	var bounds rect
	user32.NewProc("GetClientRect").Call(a.window, uintptr(unsafe.Pointer(&bounds)))
	w, h := int(float64(bounds.Right)/a.dpi), int(float64(bounds.Bottom)/a.dpi)
	if w < 850 || h < 610 {
		return
	}
	a.theme.inputs = nil
	a.theme.filter = rect{}
	a.theme.search = rect{}
	a.theme.processHeader = rect{}
	place := func(handle uintptr, x, y, width, height int) {
		if handle == a.search || handle == a.proxy || handle == a.user || handle == a.password {
			a.theme.inputs = append(a.theme.inputs, inputFrame{a.physicalRect(x, y, width, height), handle})
			inset := 12
			if handle == a.search {
				a.theme.search = a.physicalRect(x, y, width, height)
				inset = 36
			}
			x, y, width, height = x+inset, y+8, width-inset-12, height-16
		}
		if handle == a.tree || handle == a.logBox {
			a.theme.inputs = append(a.theme.inputs, inputFrame{a.physicalRect(x, y, width, height), handle})
			if handle == a.tree {
				a.theme.processHeader = a.physicalRect(x+10, y+4, width-20, 34)
				x, y, width, height = x+10, y+40, width-20, height-50
			} else {
				x, y, width, height = x+10, y+10, width-20, height-20
			}
		}
		move(handle, a.px(x), a.px(y), a.px(width), a.px(height))
	}
	// Each page owns its controls. Shared navigation, session actions and status
	// remain visible while a running session continues independently of the page.
	pages := [][]uintptr{
		{a.ruleTitle, a.rulesList, a.ruleDetail, a.browse, a.remove, a.chooseProcess, a.emptyTitle, a.emptyDescription, a.reconnect},
		{a.processTitle, a.search, a.viewMode, a.viewTree, a.refresh, a.tree, a.selection, a.addPID, a.temporary},
		{a.proxyTitle, a.proxyLabel, a.proxy, a.userLabel, a.user, a.passwordLabel, a.password, a.bypass, a.tlsName, a.settingsNote, a.diagnose},
		{a.logTitle, a.logBox, a.diagnostics},
	}
	for index, controls := range pages {
		for _, handle := range controls {
			show(handle, index == a.page)
		}
	}
	const sidebar = 164
	x, width := sidebar+28, w-sidebar-56
	a.theme.header = a.physicalRect(0, 0, sidebar, h)
	a.theme.status = a.physicalRect(16, h-104, 132, 28)
	a.theme.panels = nil
	place(a.logo, 20, 26, 26, 26)
	place(a.title, 55, 23, 106, 31)
	place(a.subtitle, 21, 62, 130, 22)
	for i, handle := range a.nav {
		place(handle, 12, 114+i*48, 140, 38)
	}
	place(a.status, 20, h-102, 124, 24)
	place(a.elevate, 16, h-62, 132, 30)
	titles := []string{"应用代理", "运行进程", "代理设置", "连接记录"}
	descriptions := []string{"按应用分配代理，子进程自动跟随。", "找到目标进程，添加到代理应用。", "配置应用使用的 SOCKS5 上游。", "查看代理连接、域名识别和运行诊断。"}
	setText(a.pageTitle, titles[a.page])
	setText(a.pageDescription, descriptions[a.page])
	place(a.pageTitle, x, 25, width-150, 32)
	place(a.pageDescription, x, 63, width, 22)
	place(a.start, w-140, 28, 112, 36)
	place(a.stop, w-140, 28, 112, 36)
	show(a.start, a.session == nil)
	show(a.stop, a.session != nil)
	place(a.endpoint, x, h-33, width, 22)
	setText(a.endpoint, "上游  SOCKS5  ·  "+getText(a.proxy))
	metricWidth := (width - 30) / 4
	for i := 0; i < 4; i++ {
		left := x + i*(metricWidth+10)
		if a.page == 0 {
			a.theme.panels = append(a.theme.panels, a.physicalRect(left, 105, metricWidth, 126))
		}
		show(a.metricLabels[i], a.page == 0)
		show(a.metricValues[i], a.page == 0)
		show(a.metricNotes[i], a.page == 0)
		place(a.metricLabels[i], left+16, 117, metricWidth-32, 19)
		place(a.metricValues[i], left+16, 141, metricWidth-32, 28)
		place(a.metricNotes[i], left+16, 208, metricWidth-32, 19)
	}
	bottom := h - 58
	switch a.page {
	case 0:
		empty := len(a.rules) == 0
		place(a.ruleTitle, x, 257, width-260, 26)
		place(a.chooseProcess, w-276, 251, 126, 34)
		place(a.browse, w-140, 251, 112, 34)
		place(a.rulesList, x, 302, width, bottom-352)
		place(a.ruleDetail, x, bottom-31, width-250, 24)
		place(a.remove, w-260, bottom-36, 104, 31)
		place(a.reconnect, w-146, bottom-36, 118, 31)
		show(a.rulesList, !empty)
		show(a.ruleDetail, !empty)
		show(a.remove, !empty)
		show(a.reconnect, !empty)
		show(a.emptyTitle, empty)
		show(a.emptyDescription, empty)
		center := (302+bottom-50)/2 - 40
		place(a.emptyTitle, x, center+50, width, 26)
		place(a.emptyDescription, x, center+84, width, 24)
	case 1:
		place(a.search, x, 116, width-300, 38)
		a.theme.filter = a.physicalRect(w-316, 116, 196, 38)
		place(a.viewMode, w-312, 120, 88, 30)
		place(a.viewTree, w-222, 120, 98, 30)
		place(a.refresh, w-108, 116, 80, 38)
		place(a.processTitle, x, 172, width, 23)
		place(a.tree, x, 207, width, bottom-298)
		place(a.selection, x, bottom-83, width, 40)
		place(a.addPID, x, bottom-34, 145, 33)
		place(a.temporary, x+164, bottom-34, 230, 33)
	case 2:
		formWidth := min(width, 530)
		place(a.proxyTitle, x, 116, formWidth, 27)
		place(a.proxyLabel, x, 155, formWidth, 22)
		place(a.proxy, x, 182, formWidth, 38)
		half := (formWidth - 18) / 2
		place(a.userLabel, x, 234, half, 22)
		place(a.passwordLabel, x+half+18, 234, half, 22)
		place(a.user, x, 261, half, 38)
		place(a.password, x+half+18, 261, half, 38)
		place(a.bypass, x, 314, half, 28)
		place(a.tlsName, x+half+18, 314, half, 28)
		place(a.settingsNote, x, 356, formWidth, 45)
		place(a.diagnose, x, 415, 132, 35)
	case 3:
		place(a.logTitle, x, 116, width, 26)
		place(a.diagnostics, x, 156, width, 40)
		place(a.logBox, x, 208, width, bottom-208)
	}
	user32.NewProc("RedrawWindow").Call(a.window, 0, 0, 0x0001|0x0004|0x0080|0x0100)
}
