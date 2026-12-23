package main

import (
	"os"
	"syscall"
	"unsafe"

	"appproxy/internal/ui"
)

func main() {
	if err := ui.Run(os.Args[1:]); err != nil {
		message, _ := syscall.UTF16PtrFromString(err.Error())
		title, _ := syscall.UTF16PtrFromString("AppProxy")
		syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
	}
}
