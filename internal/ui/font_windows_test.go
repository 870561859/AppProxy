package ui

import (
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func TestUIFontResolvesToYaHei(t *testing.T) {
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
	if !strings.Contains(strings.ToLower(name), "yahei") && !strings.Contains(name, "雅黑") {
		t.Fatalf("unexpected substituted UI font: %q", name)
	}
	chars, _ := syscall.UTF16FromString("应用代理长期规则临时进程")
	glyphs := make([]uint16, len(chars)-1)
	result, _, _ := gdi.NewProc("GetGlyphIndicesW").Call(dc, uintptr(unsafe.Pointer(&chars[0])), uintptr(len(glyphs)), uintptr(unsafe.Pointer(&glyphs[0])), 1)
	if result == 0xffffffff {
		t.Fatal("cannot check Chinese font glyphs")
	}
	for i, glyph := range glyphs {
		if glyph == 0xffff {
			t.Fatalf("UI font lacks glyph %U", chars[i])
		}
	}
}
