package ui

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	core   = syscall.NewLazyDLL("kernel32.dll")
	gdi    = syscall.NewLazyDLL("gdi32.dll")
	comctl = syscall.NewLazyDLL("comctl32.dll")
	comdlg = syscall.NewLazyDLL("comdlg32.dll")
	shell  = syscall.NewLazyDLL("shell32.dll")
	send   = user32.NewProc("SendMessageW")
)

const (
	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmClose          = 0x0010
	wmGetMinMaxInfo  = 0x0024
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmNotify         = 0x004E
	wmCtlColorStatic = 0x0138
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsTabStop        = 0x00010000
	wsVScroll        = 0x00200000
	wsHScroll        = 0x00100000
	tvInsert         = 0x1132
	tvDelete         = 0x1101
	tvExpand         = 0x1102
	tvNext           = 0x110A
	tvSelect         = 0x110B
	tvGetItemState   = 0x1127
	tvRoot           = ^uintptr(0xffff)
	tvLast           = ^uintptr(0xfffd)
	tvCaret          = 9
	lbAdd            = 0x0180
	lbReset          = 0x0184
	lbGetSel         = 0x0188
	lbSetSel         = 0x0186
	checkGet         = 0x00F0
	checkSet         = 0x00F1
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type minMaxInfo struct{ Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack point }
type message struct {
	HWND           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	SmallIcon                          uintptr
}
type treeItem struct {
	Mask                                    uint32
	Handle                                  uintptr
	State, StateMask                        uint32
	Text                                    *uint16
	TextMax, Image, SelectedImage, Children int32
	Param                                   uintptr
}
type treeInsert struct {
	Parent, After uintptr
	Item          treeItem
}
type notifyHeader struct {
	From, ID uintptr
	Code     int32
}
type openFileName struct {
	Size                         uint32
	Owner, Instance              uintptr
	Filter, CustomFilter         *uint16
	MaxCustomFilter, FilterIndex uint32
	File                         *uint16
	MaxFile                      uint32
	FileTitle                    *uint16
	MaxFileTitle                 uint32
	InitialDir, Title            *uint16
	Flags                        uint32
	FileOffset, FileExtension    uint16
	DefExt                       *uint16
	CustomData, Hook             uintptr
	Template                     *uint16
	Reserved                     uintptr
	Reserved2, FlagsEx           uint32
}

func w(s string) *uint16    { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }
func setText(h uintptr, s string) {
	if h != 0 && getText(h) != s {
		user32.NewProc("SetWindowTextW").Call(h, ptr(w(s)))
	}
}
func getText(h uintptr) string {
	n, _, _ := user32.NewProc("GetWindowTextLengthW").Call(h)
	buf := make([]uint16, n+1)
	user32.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}
func enable(h uintptr, on bool) {
	var value uintptr
	if on {
		value = 1
	}
	user32.NewProc("EnableWindow").Call(h, value)
}
func move(h uintptr, x, y, width, height int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	user32.NewProc("MoveWindow").Call(h, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0)
}
func checked(h uintptr) bool { r, _, _ := send.Call(h, checkGet, 0, 0); return r == 1 }
func setChecked(h uintptr, value bool) {
	var v uintptr
	if value {
		v = 1
	}
	send.Call(h, checkSet, v, 0)
}
func isAdmin() bool { r, _, _ := shell.NewProc("IsUserAnAdmin").Call(); return r != 0 }
func alert(h uintptr, text string) {
	user32.NewProc("MessageBoxW").Call(h, ptr(w(text)), ptr(w("AppProxy")), 0x40)
}
func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

func chooseEXE(owner uintptr) (string, error) {
	buffer := make([]uint16, 32768)
	filter := []uint16{'E', 'X', 'E', ' ', '(', '*', '.', 'e', 'x', 'e', ')', 0, '*', '.', 'e', 'x', 'e', 0, 0}
	data := openFileName{Size: uint32(unsafe.Sizeof(openFileName{})), Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &buffer[0], MaxFile: uint32(len(buffer)), Title: w("选择需要代理的程序"), Flags: 0x00001000 | 0x00000800 | 0x00080000 | 0x00000008, DefExt: w("exe")}
	r, _, _ := comdlg.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&data)))
	if r == 0 {
		code, _, _ := comdlg.NewProc("CommDlgExtendedError").Call()
		if code != 0 {
			return "", fmt.Errorf("文件选择失败：%d", code)
		}
		return "", nil
	}
	return syscall.UTF16ToString(buffer), nil
}

func makeFont(height int, bold bool, dpi float64) uintptr {
	// LOGFONT keeps the face name in the same allocation as the other settings.
	// Avoid passing a temporary UTF-16 allocation as an untracked uintptr.
	var spec struct {
		Height, Width, Escapement, Orientation, Weight       int32
		Italic, Underline, StrikeOut, Charset                byte
		OutPrecision, ClipPrecision, Quality, PitchAndFamily byte
		Face                                                 [32]uint16
	}
	spec.Height = -int32(float64(height) * dpi)
	spec.Weight = 400
	if bold {
		spec.Weight = 600
	}
	spec.Charset, spec.Quality = 1, 5
	face, _ := syscall.UTF16FromString("DengXian")
	copy(spec.Face[:], face)
	h, _, _ := gdi.NewProc("CreateFontIndirectW").Call(uintptr(unsafe.Pointer(&spec)))
	return h
}

func (a *app) control(class, text string, style uint32, id int) uintptr {
	var ex uintptr
	if class == "SysTreeView32" {
		style |= 0x00800000 // thin native border rather than a sunken client edge
	}
	h, _, _ := user32.NewProc("CreateWindowExW").Call(ex, ptr(w(class)), ptr(w(text)), uintptr(style|wsChild|wsVisible), 0, 0, 1, 1, a.window, uintptr(id), a.instance, 0)
	if h != 0 {
		send.Call(h, wmSetFont, a.font, 1)
	}
	return h
}

func treeAdd(tree, parent uintptr, text string, pid uint32) uintptr {
	item := treeInsert{Parent: parent, After: tvLast, Item: treeItem{Mask: 1 | 4, Text: w(text), Param: uintptr(pid)}}
	h, _, _ := send.Call(tree, tvInsert, 0, uintptr(unsafe.Pointer(&item)))
	return h
}

func listAdd(list uintptr, text string) { send.Call(list, lbAdd, 0, ptr(w(text))) }
func listSelected(list uintptr) int {
	r, _, _ := send.Call(list, lbGetSel, 0, 0)
	if r == ^uintptr(0) {
		return -1
	}
	return int(r)
}
