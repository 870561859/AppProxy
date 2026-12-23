package ui

import (
	"fmt"
	"unsafe"
)

// Native tree interaction and accessibility remain intact; a post-paint pass
// places metadata in fixed columns without changing the process model.
type treeCustomDraw struct {
	Header                notifyHeader
	Stage                 uint32
	DC                    uintptr
	Bounds                rect
	Item                  uintptr
	State                 uint32
	Param                 uintptr
	TextColor, Background uint32
	Level                 int32
}

func (a *app) processColumnPositions(width int) (pid, parent, status int) {
	status = width - a.px(80)
	parent = status - a.px(92)
	pid = parent - a.px(88)
	return
}

func (a *app) drawProcessHeader(dc uintptr) {
	r := a.theme.processHeader
	fill(dc, r, a.theme.logBrush)
	var client rect
	user32.NewProc("GetClientRect").Call(a.tree, uintptr(unsafe.Pointer(&client)))
	width := int(client.Right)
	if width == 0 {
		width = int(r.Right - r.Left)
	}
	pid, parent, status := a.processColumnPositions(width)
	for _, c := range []struct {
		left, right int
		text        string
	}{
		{a.px(12), pid - a.px(12), "进程名称"}, {pid, parent, "PID"}, {parent, status, "父 PID"}, {status, width, "状态"},
	} {
		bounds := rect{r.Left + int32(c.left), r.Top, r.Left + int32(c.right), r.Bottom}
		drawTextAt(dc, a.theme.smallFont, c.text, bounds, colorMuted, 0x4)
	}
}

func (a *app) drawProcessNotification(d *treeCustomDraw) uintptr {
	switch d.Stage {
	case 1:
		return 0x20 // notify for each item
	case 0x10001:
		return 0x10 // let the tree paint expansion arrows first
	case 0x10002:
		p, ok := a.processes[uint32(d.Param)]
		if !ok {
			return 0
		}
		var textBounds, client rect
		*(*uintptr)(unsafe.Pointer(&textBounds)) = d.Item
		if ok, _, _ := send.Call(a.tree, 0x1104, 1, uintptr(unsafe.Pointer(&textBounds))); ok == 0 {
			return 0
		}
		user32.NewProc("GetClientRect").Call(a.tree, uintptr(unsafe.Pointer(&client)))
		// Keep native arrows and hierarchy indentation on the left.
		row := rect{max(0, textBounds.Left-int32(a.px(3))), textBounds.Top, client.Right, textBounds.Bottom}
		bg := colorCard
		if d.State&1 != 0 {
			bg = rgb(240, 237, 254)
		}
		brush := solidBrush(bg)
		fill(d.DC, row, brush)
		gdi.NewProc("DeleteObject").Call(brush)
		pid, parent, status := a.processColumnPositions(int(client.Right))
		nameBounds := rect{max(textBounds.Left, int32(a.px(12))), row.Top, int32(pid - a.px(14)), row.Bottom}
		drawTextAt(d.DC, a.font, p.Name, nameBounds, colorText, 0x4)
		for _, c := range []struct {
			left, right int
			text        string
		}{
			{pid, parent, fmt.Sprint(p.PID)}, {parent, status, fmt.Sprint(p.Parent)},
		} {
			drawTextAt(d.DC, a.theme.smallFont, c.text, rect{int32(c.left), row.Top, int32(c.right), row.Bottom}, colorMuted, 0x4)
		}
		if a.marked[p.PID] {
			label := "已添加"
			if a.session != nil {
				label = "代理中"
			}
			badge := rect{int32(status), row.Top + int32(a.px(6)), client.Right - int32(a.px(8)), row.Bottom - int32(a.px(6))}
			rounded(d.DC, badge, a.px(8), rgb(232, 246, 239), rgb(232, 246, 239))
			drawTextAt(d.DC, a.theme.smallFont, label, badge, colorActive, 0x1|0x4)
		} else {
			drawTextAt(d.DC, a.theme.smallFont, "—", rect{int32(status), row.Top, client.Right, row.Bottom}, rgb(172, 180, 193), 0x4)
		}
	}
	return 0
}
