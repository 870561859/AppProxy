package ui

import (
	"testing"
	"unsafe"
)

func TestTrayLifecycleColors(t *testing.T) {
	cases := []struct {
		starting, stopping, running bool
		message                     string
		want                        trayState
	}{
		{false, false, false, "已停止", trayIdle},
		{true, false, false, "正在启动", trayBusy},
		{false, false, true, "代理运行中", trayRunning},
		{false, true, true, "正在停止", trayBusy},
		{false, false, false, "启动失败", trayFailed},
	}
	for _, c := range cases {
		if got := trayStatus(c.starting, c.stopping, c.running, c.message); got != c.want {
			t.Fatalf("%s: got %d, want %d", c.message, got, c.want)
		}
	}
	if unsafe.Sizeof(notifyIconData{}) != 976 {
		t.Fatalf("unexpected NOTIFYICONDATAW x64 size: %d", unsafe.Sizeof(notifyIconData{}))
	}
}

func TestEmbeddedIcons(t *testing.T) {
	for _, data := range [][]byte{appIconData, idleIconData, activeIconData, busyIconData, errorIconData} {
		h := icoHandle(data, 20)
		if h == 0 {
			t.Fatal("Windows could not load embedded ICO")
		}
		user32.NewProc("DestroyIcon").Call(h)
	}
}
