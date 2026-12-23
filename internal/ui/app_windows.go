package ui

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"appproxy/internal/engine"
	"appproxy/internal/process"
)

const (
	idSearch = 101 + iota
	idRefresh
	idTree
	idAddPID
	idAddPath
	idBrowse
	idRemove
	idRules
	idStart
	idStop
	idElevate
	idDiagnose
	idReconnect
	idViewMode
)

type startResult struct {
	session    *engine.Session
	err        error
	diagnostic bool
}
type app struct {
	window, instance, font, titleFont, brush                                                 uintptr
	dpi                                                                                      float64
	admin                                                                                    bool
	settings                                                                                 settings
	title, subtitle, status, elevate, logo                                                   uintptr
	processTitle, search, viewMode, refresh, tree, selection, addPID, addPath                uintptr
	proxyTitle, proxyLabel, proxy, userLabel, user, passwordLabel, password, bypass, tlsName uintptr
	ruleTitle, rulesList, ruleDetail, browse, remove, diagnose, reconnect, start, stop       uintptr
	metricLabels, metricValues                                                               [4]uintptr
	diagnostics, logTitle, logBox                                                            uintptr
	theme                                                                                    desktopTheme
	tray                                                                                     trayController
	stateText                                                                                string
	processes                                                                                map[uint32]process.Info
	marked                                                                                   map[uint32]bool
	handles                                                                                  map[uint32]uintptr
	byHandle                                                                                 map[uintptr]uint32
	rebuilding                                                                               bool
	rules                                                                                    []rule
	session                                                                                  *engine.Session
	cancel                                                                                   context.CancelFunc
	starting, stopping, closing                                                              bool
	results                                                                                  chan startResult
	logs                                                                                     chan string
	logLines                                                                                 []string
	lastRefresh                                                                              time.Time
	lastStats                                                                                engine.Stats
}

var active *app

func Run(args []string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32.NewProc("SetProcessDPIAware").Call()
	init := struct{ Size, Classes uint32 }{8, 2}
	comctl.NewProc("InitCommonControlsEx").Call(uintptr(unsafe.Pointer(&init)))
	a := &app{settings: loadSettings(), admin: isAdmin(), dpi: 1, results: make(chan startResult, 1), logs: make(chan string, 256)}
	exitRequested := slices.Contains(args, "--exit")
	classID := "AppProxyGoDesktopUser"
	if a.admin {
		classID = "AppProxyGoDesktopAdmin"
	}
	mutex, _, mutexErr := core.NewProc("CreateMutexW").Call(0, 0, ptr(w("Local\\"+classID)))
	if mutex == 0 {
		return fmt.Errorf("创建程序实例锁失败：%w", mutexErr)
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))
	if mutexErr == syscall.Errno(183) {
		for i := 0; i < 20; i++ {
			existing, _, _ := user32.NewProc("FindWindowW").Call(ptr(w(classID)), 0)
			if existing != 0 {
				message := uintptr(wmRestoreWindow)
				if exitRequested {
					message = wmExplicitExit
				}
				user32.NewProc("PostMessageW").Call(existing, message, 0, 0)
				return nil
			}
			time.Sleep(50 * time.Millisecond)
		}
		return nil
	}
	if exitRequested {
		return nil
	}
	a.rules = append([]rule(nil), a.settings.Rules...)
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--resume-pid=") {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(arg, "--resume-pid="), ",")
		if len(parts) != 2 {
			continue
		}
		pid, err := strconv.ParseUint(parts[0], 10, 32)
		if err != nil {
			continue
		}
		created, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			continue
		}
		actual, path, err := process.Identify(uint32(pid), true)
		if err == nil && actual == created {
			a.rules = append(a.rules, rule{PID: uint32(pid), Created: created, Name: filepath.Base(path)})
		}
	}
	if p := user32.NewProc("GetDpiForSystem"); p.Find() == nil {
		dpi, _, _ := p.Call()
		if dpi != 0 {
			a.dpi = float64(dpi) / 96
		}
	}
	a.instance, _, _ = core.NewProc("GetModuleHandleW").Call(0)
	a.font = makeFont(15, false, a.dpi)
	a.titleFont = makeFont(29, true, a.dpi)
	a.brush = solidBrush(colorBackground)
	a.initTheme()
	a.initIcons()
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	className := w(classID)
	class := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Proc: syscall.NewCallback(windowProc), Instance: a.instance, Icon: a.tray.appIcon, SmallIcon: a.tray.smallIcon, Cursor: cursor, Background: a.brush, ClassName: className}
	atom, _, err := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		return fmt.Errorf("注册窗口失败：%w", err)
	}
	active = a
	a.window, _, err = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(className)), ptr(w("AppProxy 0.3.0 · 进程代理")), 0x00CF0000|0x02000000, 0x80000000, 0x80000000, uintptr(a.px(1240)), uintptr(a.px(905)), 0, 0, a.instance, 0)
	if a.window == 0 {
		return fmt.Errorf("创建窗口失败：%w", err)
	}
	a.build()
	a.layout()
	a.refreshProcesses(true)
	a.refreshRules()
	a.setState("已停止")
	if !a.addTray() {
		a.appendLog("系统托盘暂不可用，关闭窗口将退出程序。")
	}
	if !a.admin {
		a.appendLog("启动代理需要管理员权限。可以点击右上角“管理员重启”。")
	}
	user32.NewProc("SetTimer").Call(a.window, 1, 250, 0)
	user32.NewProc("ShowWindow").Call(a.window, 5)
	user32.NewProc("UpdateWindow").Call(a.window)
	var msg message
	for {
		r, _, err := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) == -1 {
			return err
		}
		if r == 0 {
			break
		}
		user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
		user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
	gdi.NewProc("DeleteObject").Call(a.font)
	gdi.NewProc("DeleteObject").Call(a.titleFont)
	gdi.NewProc("DeleteObject").Call(a.brush)
	a.removeTray()
	a.releaseTheme()
	a.releaseIcons()
	active = nil
	return nil
}

func (a *app) px(n int) int              { return int(float64(n)*a.dpi + 0.5) }
func (a *app) label(text string) uintptr { return a.control("STATIC", text, 0, 0) }
func (a *app) button(text string, id int) uintptr {
	return a.control("BUTTON", text, wsTabStop|0x000B, id)
}
func (a *app) edit(text string, style uint32, id int) uintptr {
	return a.control("EDIT", text, wsTabStop|style, id)
}

func (a *app) build() {
	a.logo = a.control("STATIC", "", 3, 0)
	send.Call(a.logo, 0x0170, a.tray.appIcon, 0)
	a.title = a.label("AppProxy")
	send.Call(a.title, wmSetFont, a.titleFont, 1)
	a.subtitle = a.label("进程级网络代理  ·  v0.3.0")
	a.status = a.control("STATIC", "", 1|0x200, 0)
	a.elevate = a.button("管理员重启", idElevate)
	a.processTitle = a.label("运行进程 · 全部进程")
	send.Call(a.processTitle, wmSetFont, a.theme.headingFont, 1)
	a.search = a.edit("", 0x0080, idSearch)
	send.Call(a.search, 0x1501, 1, ptr(w("搜索进程名或 PID")))
	a.refresh = a.button("刷新", idRefresh)
	a.viewMode = a.control("COMBOBOX", "", wsTabStop|wsVScroll|3, idViewMode)
	send.Call(a.viewMode, 0x0143, 0, ptr(w("全部进程")))
	send.Call(a.viewMode, 0x0143, 0, ptr(w("父子进程树")))
	send.Call(a.viewMode, 0x014E, 0, 0)
	a.tree = a.control("SysTreeView32", "", wsTabStop|wsVScroll|0x0001|0x0002|0x0004|0x0020, idTree)
	send.Call(a.tree, 0x111B, uintptr(a.px(26)), 0)
	syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme").Call(a.tree, ptr(w("Explorer")), 0)
	send.Call(a.tree, 0x111D, 0, rgb(255, 255, 255))
	send.Call(a.tree, 0x111E, 0, rgb(37, 47, 60))
	a.selection = a.label("选择一个进程")
	a.addPID = a.button("添加进程树", idAddPID)
	a.addPath = a.button("添加程序路径", idAddPath)
	a.proxyTitle = a.label("代理设置")
	send.Call(a.proxyTitle, wmSetFont, a.theme.headingFont, 1)
	a.proxyLabel = a.label("SOCKS5 地址")
	a.proxy = a.edit(a.settings.Proxy, 0x0080, 0)
	a.userLabel = a.label("用户名（可选）")
	a.user = a.edit(a.settings.Username, 0x0080, 0)
	a.passwordLabel = a.label("密码（可选）")
	a.password = a.edit("", 0x0080|0x0020, 0)
	a.bypass = a.control("BUTTON", "局域网直连", wsTabStop|3, 0)
	setChecked(a.bypass, a.settings.BypassLAN)
	a.tlsName = a.control("BUTTON", "TLS 域名解析", wsTabStop|3, 0)
	setChecked(a.tlsName, a.settings.ResolveTLSName)
	a.ruleTitle = a.label("代理规则 · 自动包含子孙进程")
	send.Call(a.ruleTitle, wmSetFont, a.theme.headingFont, 1)
	a.rulesList = a.control("LISTBOX", "", wsTabStop|wsVScroll|wsHScroll|0x0001|0x0100, idRules)
	a.ruleDetail = a.label("")
	a.browse = a.button("选择 EXE", idBrowse)
	a.remove = a.button("移除规则", idRemove)
	a.diagnose = a.button("规则诊断", idDiagnose)
	a.start = a.button("启动代理", idStart)
	a.stop = a.button("停止", idStop)
	a.reconnect = a.button("重连旧连接", idReconnect)
	for i, name := range []string{"代理进程", "活动连接", "累计上传", "累计下载"} {
		a.metricLabels[i] = a.label(name)
		send.Call(a.metricLabels[i], wmSetFont, a.theme.smallFont, 1)
		value := "0"
		if i >= 2 {
			value = "0 B"
		}
		a.metricValues[i] = a.label(value)
		send.Call(a.metricValues[i], wmSetFont, a.theme.metricFont, 1)
	}
	a.diagnostics = a.label("新连接命中 0    局域网直连 0    代理失败 0    未识别 PID 0")
	send.Call(a.diagnostics, wmSetFont, a.theme.smallFont, 1)
	a.logTitle = a.label("运行记录")
	send.Call(a.logTitle, wmSetFont, a.theme.headingFont, 1)
	a.logBox = a.control("EDIT", "", wsVScroll|0x0004|0x0040|0x0800, 0)
	send.Call(a.logBox, wmSetFont, a.theme.logFont, 1)
	send.Call(a.selection, wmSetFont, a.theme.smallFont, 1)
	send.Call(a.ruleDetail, wmSetFont, a.theme.smallFont, 1)
	if a.admin {
		enable(a.elevate, false)
		setText(a.elevate, "管理员模式")
	}
}

func (a *app) layout() {
	if a.tree == 0 || a.window == 0 {
		return
	}
	var client rect
	user32.NewProc("GetClientRect").Call(a.window, uintptr(unsafe.Pointer(&client)))
	w, h := int(float64(client.Right)/a.dpi), int(float64(client.Bottom)/a.dpi)
	if w < 995 || h < 765 {
		return
	}
	place := func(handle uintptr, x, y, width, height int) {
		move(handle, a.px(x), a.px(y), a.px(width), a.px(height))
	}
	const margin, gap, pad = 20, 16, 17
	a.theme.header = a.physicalRect(0, 0, w, 99)
	a.theme.status = a.physicalRect(w-558, 30, 162, 38)
	place(a.logo, 26, 24, 48, 48)
	place(a.title, 87, 17, 330, 40)
	place(a.subtitle, 88, 58, 430, 24)
	place(a.status, w-550, 33, 146, 32)
	place(a.start, w-382, 30, 112, 38)
	place(a.stop, w-260, 30, 88, 38)
	place(a.elevate, w-162, 30, 142, 38)
	width := w - margin*2
	a.theme.panels = nil
	metricWidth := (width - 3*gap) / 4
	for i := 0; i < 4; i++ {
		x := margin + i*(metricWidth+gap)
		cw := metricWidth
		if i == 3 {
			cw = w - margin - x
		}
		a.theme.panels = append(a.theme.panels, a.physicalRect(x, 115, cw, 84))
		place(a.metricLabels[i], x+pad, 127, cw-2*pad, 21)
		place(a.metricValues[i], x+pad, 150, cw-2*pad, 38)
	}
	bodyTop, bodyBottom := 215, h-176
	leftWidth := int(float64(width-gap) * .55)
	rightX := margin + leftWidth + gap
	rightWidth := width - gap - leftWidth
	a.theme.panels = append(a.theme.panels, a.physicalRect(margin, bodyTop, leftWidth, bodyBottom-bodyTop), a.physicalRect(rightX, bodyTop, rightWidth, bodyBottom-bodyTop))
	lx, lw := margin+pad, leftWidth-2*pad
	place(a.processTitle, lx, bodyTop+14, lw, 29)
	place(a.search, lx, bodyTop+49, lw-218, 32)
	place(a.viewMode, lx+lw-210, bodyTop+49, 126, 150)
	place(a.refresh, lx+lw-76, bodyTop+49, 76, 32)
	place(a.tree, lx, bodyTop+90, lw, bodyBottom-bodyTop-189)
	place(a.selection, lx, bodyBottom-94, lw, 42)
	place(a.addPID, lx, bodyBottom-43, (lw-10)/2, 32)
	place(a.addPath, lx+(lw-10)/2+10, bodyBottom-43, (lw-10)/2, 32)
	rx, rw := rightX+pad, rightWidth-2*pad
	place(a.proxyTitle, rx, bodyTop+14, rw, 29)
	place(a.proxyLabel, rx, bodyTop+49, rw, 22)
	place(a.proxy, rx, bodyTop+72, rw, 32)
	half := (rw - 12) / 2
	place(a.userLabel, rx, bodyTop+111, half, 22)
	place(a.passwordLabel, rx+half+12, bodyTop+111, half, 22)
	place(a.user, rx, bodyTop+133, half, 32)
	place(a.password, rx+half+12, bodyTop+133, half, 32)
	place(a.bypass, rx, bodyTop+173, half, 26)
	place(a.tlsName, rx+half+12, bodyTop+173, half, 26)
	place(a.ruleTitle, rx, bodyTop+211, rw, 27)
	place(a.rulesList, rx, bodyTop+242, rw, bodyBottom-bodyTop-330)
	place(a.ruleDetail, rx, bodyBottom-86, rw, 36)
	fourth := (rw - 21) / 4
	for i, handle := range []uintptr{a.browse, a.remove, a.diagnose, a.reconnect} {
		cw := fourth
		if i == 3 {
			cw = rw - i*(fourth+7)
		}
		place(handle, rx+i*(fourth+7), bodyBottom-43, cw, 32)
	}
	logTop := bodyBottom + 14
	a.theme.panels = append(a.theme.panels, a.physicalRect(margin, logTop, width, h-logTop-16))
	place(a.logTitle, margin+pad, logTop+10, 130, 25)
	place(a.diagnostics, margin+pad+130, logTop+13, width-2*pad-130, 24)
	place(a.logBox, margin+pad, logTop+39, width-2*pad, h-logTop-70)
	user32.NewProc("InvalidateRect").Call(a.window, 0, 1)
}

func (a *app) currentSettings() settings {
	return settings{Proxy: strings.TrimSpace(getText(a.proxy)), Username: getText(a.user), BypassLAN: checked(a.bypass), ResolveTLSName: checked(a.tlsName), Rules: a.rules}
}
func (a *app) persist() {
	if err := saveSettings(a.currentSettings()); err != nil {
		a.appendLog("保存设置失败：" + err.Error())
	}
}
func (a *app) appendLog(message string) {
	a.logLines = append(a.logLines, time.Now().Format("15:04:05")+"  "+message)
	if len(a.logLines) > 120 {
		a.logLines = a.logLines[len(a.logLines)-120:]
	}
	setText(a.logBox, strings.Join(a.logLines, "\r\n"))
	send.Call(a.logBox, 0x00B1, ^uintptr(0), ^uintptr(0))
	send.Call(a.logBox, 0x00B7, 0, 0)
}
func (a *app) setState(message string) {
	a.stateText = message
	a.updateTray()
	setText(a.status, message)
	busy := a.starting || a.stopping || a.session != nil || a.closing
	for _, h := range []uintptr{a.proxy, a.user, a.password, a.bypass, a.tlsName, a.addPID, a.addPath, a.browse, a.remove, a.diagnose} {
		enable(h, !busy)
	}
	enable(a.start, !busy)
	enable(a.stop, a.session != nil && !a.stopping && !a.closing)
	enable(a.reconnect, a.session != nil && !a.stopping && !a.closing && a.session.PendingReconnects() > 0)
	enable(a.elevate, !busy && !a.admin)
	user32.NewProc("InvalidateRect").Call(a.status, 0, 1)
	user32.NewProc("InvalidateRect").Call(a.window, 0, 1)
}

func (a *app) selectedPID() uint32 {
	item, _, _ := send.Call(a.tree, tvNext, tvCaret, 0)
	return a.byHandle[item]
}
func (a *app) showSelection() {
	if a.rebuilding {
		return
	}
	pid := a.selectedPID()
	p, ok := a.processes[pid]
	if !ok || pid == 0 {
		setText(a.selection, "选择一个进程")
		return
	}
	_, path, err := process.Identify(pid, true)
	if err != nil {
		path = "无法读取程序路径"
	}
	setText(a.selection, fmt.Sprintf("%s · PID %d\r\n%s", p.Name, pid, path))
}

func (a *app) markRules() map[uint32]bool {
	if a.session != nil {
		return a.session.Selected()
	}
	var paths []string
	var pids []uint32
	for _, r := range a.rules {
		if r.PID == 0 {
			paths = append(paths, r.Path)
			continue
		}
		if id, _, err := process.Identify(r.PID, false); err == nil && id == r.Created {
			pids = append(pids, r.PID)
		}
	}
	if len(paths)+len(pids) == 0 {
		return map[uint32]bool{}
	}
	matcher, err := process.NewMatcher(paths, pids)
	if err != nil {
		return map[uint32]bool{}
	}
	defer matcher.Close()
	if err := matcher.Refresh(); err != nil {
		return map[uint32]bool{}
	}
	return matcher.Selected()
}

func (a *app) refreshProcesses(force bool) {
	table, err := process.Snapshot()
	if err != nil {
		if force {
			a.appendLog("进程列表刷新失败：" + err.Error())
		}
		return
	}
	marked := a.markRules()
	if !force && maps.Equal(table, a.processes) && maps.Equal(marked, a.marked) {
		return
	}
	oldSelected := a.selectedPID()
	firstVisible, _, _ := send.Call(a.tree, tvNext, 5, 0)
	oldFirstVisible, hadFirstVisible := a.byHandle[firstVisible]
	expanded := make(map[uint32]bool)
	for pid, handle := range a.handles {
		state, _, _ := send.Call(a.tree, tvGetItemState, handle, 0x20)
		if state&0x20 != 0 {
			expanded[pid] = true
		}
	}
	a.processes, a.marked = table, marked
	a.rebuilding = true
	defer func() { a.rebuilding = false; a.showSelection() }()
	send.Call(a.tree, 0x000B, 0, 0)
	defer func() { send.Call(a.tree, 0x000B, 1, 0); user32.NewProc("InvalidateRect").Call(a.tree, 0, 1) }()
	send.Call(a.tree, tvDelete, 0, tvRoot)
	a.handles = make(map[uint32]uintptr)
	a.byHandle = make(map[uintptr]uint32)
	query := strings.TrimSpace(getText(a.search))
	mode, _, _ := send.Call(a.viewMode, 0x0147, 0, 0)
	hierarchy := mode == 1
	style, _, _ := user32.NewProc("GetWindowLongPtrW").Call(a.tree, ^uintptr(15))
	if hierarchy {
		style = (style &^ 0x1000) | 0x0007
	} else {
		style = (style &^ 0x0007) | 0x1000
	}
	user32.NewProc("SetWindowLongPtrW").Call(a.tree, ^uintptr(15), style)
	rows := processRows(table, query, hierarchy)
	for _, row := range rows {
		p := row.Info
		parent := tvRoot
		if row.HasParent && a.handles[row.Parent] != 0 {
			parent = a.handles[row.Parent]
		}
		label := fmt.Sprintf("%s  ·  PID %d", p.Name, p.PID)
		if !hierarchy {
			label += fmt.Sprintf("  ·  父 PID %d", p.Parent)
		}
		if marked[p.PID] {
			label += "  [代理]"
		}
		handle := treeAdd(a.tree, parent, label, p.PID)
		if handle != 0 {
			a.handles[p.PID] = handle
			a.byHandle[handle] = p.PID
		}
	}
	if hierarchy {
		for _, row := range rows {
			if query != "" || expanded[row.Info.PID] || (len(expanded) == 0 && row.Depth == 0) {
				send.Call(a.tree, tvExpand, 2, a.handles[row.Info.PID])
			}
		}
	}
	if h := a.handles[oldSelected]; h != 0 && oldSelected != 0 {
		send.Call(a.tree, tvSelect, tvCaret, h)
	}
	if hadFirstVisible {
		if h := a.handles[oldFirstVisible]; h != 0 {
			send.Call(a.tree, tvSelect, 5, h)
		}
	}
	setText(a.processTitle, fmt.Sprintf("运行进程 · 显示 %d / %d · 代理标记 %d", len(a.handles), len(table), len(marked)))
	if len(a.handles) != len(rows) {
		a.appendLog(fmt.Sprintf("过程列表插入不完整：应显示 %d 个，已显示 %d 个", len(rows), len(a.handles)))
	}
}

func (a *app) refreshRules() {
	send.Call(a.rulesList, lbReset, 0, 0)
	maxWidth := 0
	for _, r := range a.rules {
		var label string
		if r.PID != 0 {
			label = fmt.Sprintf("进程树  %s · PID %d", r.Name, r.PID)
		} else {
			label = "程序  " + r.Path
		}
		listAdd(a.rulesList, label)
		maxWidth = max(maxWidth, a.px(len([]rune(label))*9+24))
	}
	send.Call(a.rulesList, 0x0194, uintptr(maxWidth), 0)
	setText(a.ruleTitle, fmt.Sprintf("代理规则 · %d 项 · 自动包含子孙进程", len(a.rules)))
	a.showRule()
	a.refreshProcesses(true)
}
func (a *app) showRule() {
	index := listSelected(a.rulesList)
	text := "请选择规则，可查看目标或移除"
	if index >= 0 && index < len(a.rules) {
		r := a.rules[index]
		if r.PID != 0 {
			text = fmt.Sprintf("PID %d · 本次运行规则", r.PID)
		} else {
			text = r.Path
		}
	}
	setText(a.ruleDetail, text)
}
func (a *app) addRule(r rule) {
	for _, old := range a.rules {
		if r.PID != 0 && old.PID == r.PID && old.Created == r.Created || r.Path != "" && old.Path != "" && samePath(old.Path, r.Path) {
			a.appendLog("规则已存在")
			return
		}
	}
	a.rules = append(a.rules, r)
	a.refreshRules()
	send.Call(a.rulesList, lbSetSel, uintptr(len(a.rules)-1), 0)
	a.showRule()
	a.persist()
}
func (a *app) addSelected(pathRule bool) {
	pid := a.selectedPID()
	p, ok := a.processes[pid]
	if !ok || pid == 0 || pid == uint32(os.Getpid()) {
		alert(a.window, "请选择一个普通应用进程。")
		return
	}
	created, path, err := process.Identify(pid, pathRule)
	if err != nil {
		alert(a.window, "无法读取进程信息："+err.Error())
		return
	}
	if pathRule {
		a.addRule(rule{Path: path})
	} else {
		a.addRule(rule{PID: pid, Created: created, Name: p.Name})
	}
}
func (a *app) elevateSelf() {
	a.persist()
	exe, err := os.Executable()
	if err != nil {
		a.appendLog(err.Error())
		return
	}
	var args []string
	for _, r := range a.rules {
		if r.PID != 0 {
			args = append(args, fmt.Sprintf("--resume-pid=%d,%d", r.PID, r.Created))
		}
	}
	result, _, _ := shell.NewProc("ShellExecuteW").Call(a.window, ptr(w("runas")), ptr(w(exe)), ptr(w(strings.Join(args, " "))), ptr(w(filepath.Dir(exe))), 1)
	if result <= 32 {
		a.appendLog("管理员启动未完成，可以重试。")
		return
	}
	user32.NewProc("PostMessageW").Call(a.window, wmExplicitExit, 0, 0)
}
func (a *app) startProxy(diagnostic bool) {
	if a.starting || a.session != nil {
		return
	}
	if !diagnostic && !a.admin {
		a.elevateSelf()
		return
	}
	if len(a.rules) == 0 {
		alert(a.window, "请先添加至少一个进程树或程序路径。")
		return
	}
	s := a.currentSettings()
	cfg := engine.Config{Proxy: s.Proxy, Username: s.Username, Password: getText(a.password), BypassLAN: s.BypassLAN, ResolveTLSName: s.ResolveTLSName, Log: func(message string) {
		select {
		case a.logs <- message:
		default:
		}
	}}
	for _, r := range a.rules {
		if r.PID != 0 {
			created, _, err := process.Identify(r.PID, false)
			if err != nil || created != r.Created {
				alert(a.window, fmt.Sprintf("进程 %d 已退出，请移除该规则并重新选择。", r.PID))
				return
			}
			cfg.PIDs = append(cfg.PIDs, r.PID)
		} else {
			cfg.Apps = append(cfg.Apps, r.Path)
		}
	}
	a.persist()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.starting = true
	if diagnostic {
		a.setState("正在诊断…")
		go func() { a.results <- startResult{err: engine.Diagnose(ctx, cfg), diagnostic: true} }()
	} else {
		a.setState("正在启动…")
		go func() { session, err := engine.Start(ctx, cfg); a.results <- startResult{session: session, err: err} }()
	}
}
func (a *app) stopProxy() {
	if a.session != nil && !a.stopping {
		a.stopping = true
		a.setState("正在停止…")
		a.session.Stop()
	}
}

func (a *app) reconnectExisting() {
	if a.session == nil || a.stopping {
		return
	}
	n := a.session.PendingReconnects()
	if n == 0 {
		a.appendLog("没有需要重连的旧外部连接")
		return
	}
	message := fmt.Sprintf("将断开最多 %d 条已选进程在启动代理前建立的外部 IPv4 TCP 连接，让应用重新连接。内网和本机连接不受影响。正在进行的网络请求可能需要重试。\n\n是否继续？", n)
	answer, _, _ := user32.NewProc("MessageBoxW").Call(a.window, ptr(w(message)), ptr(w("重新接管旧连接")), 0x00000004|0x00000030|0x00000100)
	if answer != 6 {
		return
	}
	closed, failed := a.session.ReconnectExisting()
	a.appendLog(fmt.Sprintf("重连请求完成：关闭 %d 条，失败 %d 条", closed, failed))
	a.setState("● 代理运行中")
}

func formatBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	if n < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
}
func (a *app) tick() {
	select {
	case result := <-a.results:
		a.starting = false
		if result.diagnostic {
			if result.err != nil {
				a.setState("诊断失败")
				a.appendLog(result.err.Error())
			} else {
				a.setState("诊断完成 · 未启动代理")
			}
			if a.cancel != nil {
				a.cancel()
			}
		} else if result.err != nil {
			a.setState("启动失败")
			a.appendLog(result.err.Error())
			if a.cancel != nil {
				a.cancel()
			}
		} else {
			a.session = result.session
			a.setState("● 代理运行中")
			a.refreshProcesses(true)
			if a.closing {
				a.stopProxy()
			}
		}
	default:
	}
	for i := 0; i < 50; i++ {
		select {
		case message := <-a.logs:
			a.appendLog(message)
		default:
			i = 50
		}
	}
	if a.session != nil {
		stats := a.session.Stats()
		a.lastStats = stats
		setText(a.metricValues[0], strconv.Itoa(stats.Tracked))
		setText(a.metricValues[1], strconv.FormatUint(stats.Active, 10))
		setText(a.metricValues[2], formatBytes(stats.Uploaded))
		setText(a.metricValues[3], formatBytes(stats.Downloaded))
		setText(a.diagnostics, fmt.Sprintf("总连接 %d  ·  命中 %d  ·  域名 %d  ·  内网直连 %d  ·  失败 %d  ·  中断 %d  ·  未识别 %d", stats.Connections, stats.Matched, stats.Named, stats.BypassedLAN, stats.Failed, stats.StreamErrors, stats.UnknownOwner))
		select {
		case <-a.session.Done():
			err := a.session.Wait()
			a.session = nil
			a.stopping = false
			if err != nil {
				a.appendLog("代理异常停止：" + err.Error())
				a.setState("运行失败")
			} else {
				a.setState("已停止")
			}
			a.refreshProcesses(true)
		default:
		}
	}
	if a.closing && !a.starting && a.session == nil {
		user32.NewProc("DestroyWindow").Call(a.window)
		return
	}
	if !a.tray.hidden && time.Since(a.lastRefresh) > 3*time.Second {
		a.lastRefresh = time.Now()
		a.refreshProcesses(false)
	}
}
func (a *app) command(id, notification uint16) {
	switch int(id) {
	case idSearch:
		if notification == 0x0300 {
			a.refreshProcesses(true)
		}
	case idRefresh:
		a.refreshProcesses(true)
	case idViewMode:
		if notification == 1 {
			a.refreshProcesses(true)
		}
	case idRules:
		if notification == 1 {
			a.showRule()
		}
	case idAddPID:
		a.addSelected(false)
	case idAddPath:
		a.addSelected(true)
	case idBrowse:
		if path, err := chooseEXE(a.window); err != nil {
			alert(a.window, err.Error())
		} else if path != "" {
			a.addRule(rule{Path: path})
		}
	case idRemove:
		if i := listSelected(a.rulesList); i >= 0 && i < len(a.rules) {
			a.rules = append(a.rules[:i], a.rules[i+1:]...)
			a.refreshRules()
			a.persist()
		}
	case idStart:
		a.startProxy(false)
	case idDiagnose:
		a.startProxy(true)
	case idReconnect:
		a.reconnectExisting()
	case idStop:
		a.stopProxy()
	case idElevate:
		a.elevateSelf()
	}
}
func windowProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	a := active
	if a != nil {
		if a.tray.createdMessage != 0 && msg == a.tray.createdMessage {
			a.tray.ready = false
			a.addTray()
			return 0
		}
		switch msg {
		case 0x000F: // WM_PAINT
			if a.window != 0 {
				a.paint()
				return 0
			}
		case 0x0014: // WM_ERASEBKGND
			return 1
		case 0x002B: // WM_DRAWITEM
			if lparam != 0 && a.drawButton((*drawItemStruct)(unsafe.Pointer(lparam))) {
				return 1
			}
		case wmTray:
			a.trayEvent(lparam)
			return 0
		case wmExplicitExit:
			a.requestExit()
			return 0
		case wmRestoreWindow:
			a.restoreWindow()
			return 0
		case 0x0011: // WM_QUERYENDSESSION
			return 1
		case 0x0016: // WM_ENDSESSION
			if wparam != 0 {
				a.requestExit()
			}
			return 0
		case wmSize:
			a.layout()
			return 0
		case wmGetMinMaxInfo:
			if lparam != 0 {
				info := (*minMaxInfo)(unsafe.Pointer(lparam))
				info.MinTrack = point{int32(a.px(1040)), int32(a.px(850))}
			}
			return 0
		case wmCommand:
			if a.tree != 0 {
				a.command(uint16(wparam), uint16(wparam>>16))
			}
			return 0
		case wmNotify:
			if lparam != 0 {
				n := (*notifyHeader)(unsafe.Pointer(lparam))
				if n.From == a.tree && n.Code == -451 {
					a.showSelection()
				}
			}
			return 0
		case wmTimer:
			a.tick()
			return 0
		case wmCtlColorStatic, 0x0133, 0x0134, 0x0135:
			return a.colorControl(wparam, lparam)
		case wmClose:
			if a.closing {
				a.requestExit()
			} else {
				a.hideToTray()
			}
			return 0
		case wmDestroy:
			a.removeTray()
			user32.NewProc("KillTimer").Call(hwnd, 1)
			user32.NewProc("PostQuitMessage").Call(0)
			return 0
		}
	}
	r, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}
