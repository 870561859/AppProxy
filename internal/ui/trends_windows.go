package ui

func (a *app) drawTrends(dc uintptr) {
	colors := [4]uintptr{colorAccent, rgb(61, 123, 194), rgb(26, 148, 123), rgb(72, 112, 207)}
	for series, card := range a.theme.panels {
		if series >= 4 {
			break
		}
		left, right := int(card.Left)+a.px(16), int(card.Right)-a.px(16)
		top, bottom := int(card.Top)+a.px(74), int(card.Top)+a.px(97)
		baseline, _, _ := gdi.NewProc("CreatePen").Call(0, 1, colorLine)
		old, _, _ := gdi.NewProc("SelectObject").Call(dc, baseline)
		gdi.NewProc("MoveToEx").Call(dc, uintptr(left), uintptr(bottom), 0)
		gdi.NewProc("LineTo").Call(dc, uintptr(right), uintptr(bottom))
		gdi.NewProc("SelectObject").Call(dc, old)
		gdi.NewProc("DeleteObject").Call(baseline)
		if a.trends.count < 2 {
			continue
		}
		peak := float64(1)
		for i := 0; i < a.trends.count; i++ {
			peak = max(peak, a.trends.value(series, i))
		}
		pen, _, _ := gdi.NewProc("CreatePen").Call(0, uintptr(max(1, a.px(1))), colors[series])
		old, _, _ = gdi.NewProc("SelectObject").Call(dc, pen)
		for i := 0; i < a.trends.count; i++ {
			// Keep the newest sample on the right; leave early history empty.
			x := right - (a.trends.count-1-i)*(right-left)/(trendSamples-1)
			y := bottom - int(a.trends.value(series, i)/peak*float64(bottom-top))
			if i == 0 {
				gdi.NewProc("MoveToEx").Call(dc, uintptr(x), uintptr(y), 0)
			} else {
				gdi.NewProc("LineTo").Call(dc, uintptr(x), uintptr(y))
			}
		}
		gdi.NewProc("SelectObject").Call(dc, old)
		gdi.NewProc("DeleteObject").Call(pen)
	}
}
