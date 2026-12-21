//go:build !windows && !darwin && !(linux && !android)

package system

// CenterOnPrimaryScreen 在无启动居中实现的平台始终返回 ok=false，保持默认摆放。
func CenterOnPrimaryScreen(logicalWidth, logicalHeight int) (x, y int, ok bool) {
	return 0, 0, false
}
