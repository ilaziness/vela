//go:build darwin

package system

import "github.com/ebitengine/purego"

const coreGraphicsPath = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"

// CenterOnPrimaryScreen 返回把给定窗口居中到主屏的启动坐标（点，与 SetPosition 同单位）。
// 主屏 CG 坐标原点就是屏幕左上角，取不到屏幕尺寸时 ok 为 false。
//
// 用的是整屏范围：CoreGraphics 没有 NSScreen.visibleFrame 的等价物，
// 因此菜单栏与 Dock 不参与计算（窗口高度接近屏幕高度时会被夹到顶部）。
//
// 只绑定标量签名：结构体返回值（CGRect）在 darwin/arm64 走寄存器 HFA，
// 绑定错了会直接崩进程，所以屏幕尺寸用模式的宽高。
func CenterOnPrimaryScreen(logicalWidth, logicalHeight int) (x, y int, ok bool) {
	lib, err := purego.Dlopen(coreGraphicsPath, purego.RTLD_NOW)
	if err != nil {
		return 0, 0, false
	}
	var (
		mainDisplayID   func() uint32
		copyDisplayMode func(display uint32) uintptr
		modeGetWidth    func(mode uintptr) uint64
		modeGetHeight   func(mode uintptr) uint64
		modeRelease     func(mode uintptr)
	)
	purego.RegisterLibFunc(&mainDisplayID, lib, "CGMainDisplayID")
	purego.RegisterLibFunc(&copyDisplayMode, lib, "CGDisplayCopyDisplayMode")
	purego.RegisterLibFunc(&modeGetWidth, lib, "CGDisplayModeGetWidth")
	purego.RegisterLibFunc(&modeGetHeight, lib, "CGDisplayModeGetHeight")
	purego.RegisterLibFunc(&modeRelease, lib, "CGDisplayModeRelease")

	mode := copyDisplayMode(mainDisplayID())
	if mode == 0 {
		return 0, 0, false
	}
	defer modeRelease(mode)
	width, height := int(modeGetWidth(mode)), int(modeGetHeight(mode))
	if width <= 0 || height <= 0 {
		return 0, 0, false
	}
	x, y = centeredPosition(0, 0, width, height, logicalWidth, logicalHeight)
	return x, y, true
}
