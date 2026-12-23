package ui

import (
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func TestUIFontResolvesToDengXian(t *testing.T) {
	font := makeFont(14, false, 1)
	if font == 0 {
		t.Fatal("could not create UI font")
	}
	defer gdi.NewProc("DeleteObject").Call(font)
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		t.Fatal("could not create memory DC")
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, font)
	defer gdi.NewProc("SelectObject").Call(dc, old)
	var face [64]uint16
	gdi.NewProc("GetTextFaceW").Call(dc, uintptr(len(face)), uintptr(unsafe.Pointer(&face[0])))
	name := syscall.UTF16ToString(face[:])
	if !strings.Contains(strings.ToLower(name), "dengxian") && !strings.Contains(name, "等线") {
		t.Fatalf("unexpected substituted UI font: %q", name)
	}
}
