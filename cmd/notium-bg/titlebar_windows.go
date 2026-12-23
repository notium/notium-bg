package main

import (
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

var setWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

// darkTitleBar assombrit la barre de titre, que Fyne accorde au thème de
// Windows. Une version de Windows trop ancienne garde sa barre claire.
func darkTitleBar(w fyne.Window) {
	native, ok := w.(driver.NativeWindow)
	if !ok || setWindowAttribute.Find() != nil {
		return
	}
	native.RunNative(func(context any) {
		c, ok := context.(driver.WindowsWindowContext)
		if !ok || c.HWND == 0 {
			return
		}
		const immersiveDarkMode = 20 // DWMWA_USE_IMMERSIVE_DARK_MODE
		on := int32(1)
		_, _, _ = setWindowAttribute.Call(c.HWND, immersiveDarkMode, uintptr(unsafe.Pointer(&on)), unsafe.Sizeof(on))
	})
}
