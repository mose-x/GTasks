//go:build windows

package theme

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const immersiveDarkModeAttribute = 20

var dwmapi = syscall.NewLazyDLL("dwmapi.dll")
var dwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

func setAppearance(Mode) {}

func ApplyWindow(window unsafe.Pointer, mode Mode) {
	if window == nil {
		return
	}
	var enabled int32
	if EffectiveDark(mode) {
		enabled = 1
	}
	_, _, _ = dwmSetWindowAttribute.Call(
		uintptr(window),
		immersiveDarkModeAttribute,
		uintptr(unsafe.Pointer(&enabled)),
		unsafe.Sizeof(enabled),
	)
}

func SystemDark() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err == nil && value == 0
}

func ApplyWebviewBackground(window unsafe.Pointer, colour RGB) {}
