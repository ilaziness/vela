package icons

import (
	_ "embed"

	"github.com/go-gui-org/go-gui/gui"
)

// 无边框标题栏控制图标，按各平台原生样式自绘：
// Windows 11 为 10px 画布、1px 细线，最大化/还原带圆角；
// GNOME 为 16px 网格上的符号图形（2px 描边/填充）；
// macOS 为 12px 红绿灯圆点内的悬停字形。
var (
	//go:embed win-min.svg
	winMinSVG string
	//go:embed win-max.svg
	winMaxSVG string
	//go:embed win-restore.svg
	winRestoreSVG string
	//go:embed win-close.svg
	winCloseSVG string

	//go:embed gnome-min.svg
	gnomeMinSVG string
	//go:embed gnome-max.svg
	gnomeMaxSVG string
	//go:embed gnome-restore.svg
	gnomeRestoreSVG string
	//go:embed gnome-close.svg
	gnomeCloseSVG string

	//go:embed mac-close.svg
	macCloseSVG string
	//go:embed mac-min.svg
	macMinSVG string
	//go:embed mac-max.svg
	macMaxSVG string
)

// CaptionIconCfg 配置无边框标题栏控制按钮的 SVG 图标。
type CaptionIconCfg = IconCfg

// CaptionWinMinimizeIcon 绘制 Windows 样式的最小化图标。
func CaptionWinMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(winMinSVG, cfg.Size, cfg.Color)
}

// CaptionWinMaximizeIcon 绘制 Windows 样式的最大化图标。
func CaptionWinMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(winMaxSVG, cfg.Size, cfg.Color)
}

// CaptionWinRestoreIcon 绘制 Windows 样式的还原图标。
func CaptionWinRestoreIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(winRestoreSVG, cfg.Size, cfg.Color)
}

// CaptionWinCloseIcon 绘制 Windows 样式的关闭图标。
func CaptionWinCloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(winCloseSVG, cfg.Size, cfg.Color)
}

// CaptionGnomeMinimizeIcon 绘制 GNOME 样式的最小化图标。
func CaptionGnomeMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(gnomeMinSVG, cfg.Size, cfg.Color)
}

// CaptionGnomeMaximizeIcon 绘制 GNOME 样式的最大化图标。
func CaptionGnomeMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(gnomeMaxSVG, cfg.Size, cfg.Color)
}

// CaptionGnomeRestoreIcon 绘制 GNOME 样式的还原图标。
func CaptionGnomeRestoreIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(gnomeRestoreSVG, cfg.Size, cfg.Color)
}

// CaptionGnomeCloseIcon 绘制 GNOME 样式的关闭图标。
func CaptionGnomeCloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(gnomeCloseSVG, cfg.Size, cfg.Color)
}

// CaptionMacCloseIcon 绘制 macOS 红绿灯悬停关闭图标。
func CaptionMacCloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(macCloseSVG, cfg.Size, cfg.Color)
}

// CaptionMacMinimizeIcon 绘制 macOS 红绿灯悬停最小化图标。
func CaptionMacMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(macMinSVG, cfg.Size, cfg.Color)
}

// CaptionMacMaximizeIcon 绘制 macOS 红绿灯悬停缩放图标（对角三角）。
func CaptionMacMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(macMaxSVG, cfg.Size, cfg.Color)
}
