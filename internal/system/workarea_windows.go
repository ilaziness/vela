//go:build windows

package system

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                            = windows.NewLazySystemDLL("user32.dll")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
)

const (
	spiGetWorkArea = 0x0030
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 是 -4，与 go-gui 建窗时一致。
	dpiAwarenessPerMonitorV2 = ^uintptr(3)
)

// CenterOnPrimaryScreen 返回把给定逻辑尺寸窗口居中到主屏工作区的启动坐标（物理像素）。
// 取不到工作区时 ok 为 false。
func CenterOnPrimaryScreen(logicalWidth, logicalHeight int) (x, y int, ok bool) {
	// go-gui 要到 backend.RunApp 里才声明 DPI 感知，而这里在它之前查询：
	// 进程若仍是 DPI-unaware，工作区会返回被虚拟化的坐标，居中就会算偏。
	// 先设成与 go-gui 相同的上下文，它之后重复设置同值会被系统忽略。
	_, _, _ = procSetProcessDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2)

	var work windows.Rect
	if ret, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0); ret == 0 {
		return 0, 0, false
	}
	scale := deviceScale(float64(dpiForSystem()) / 96)
	x, y = centeredPosition(
		int(work.Left), int(work.Top),
		int(work.Right-work.Left), int(work.Bottom-work.Top),
		int(float64(logicalWidth)*scale), int(float64(logicalHeight)*scale),
	)
	return x, y, true
}

// dpiForSystem 返回主屏 DPI，与 go-gui 建窗时的换算口径一致；取不到按 96 处理。
func dpiForSystem() uint32 {
	if r, _, _ := procGetDpiForSystem.Call(); r != 0 {
		return uint32(r)
	}
	return 96
}
