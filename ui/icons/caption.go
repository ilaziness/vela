package icons

import (
	_ "embed"

	"github.com/go-gui-org/go-gui/gui"
)

// 无边框标题栏控制图标，按各平台原生样式自绘：
// Windows 11 为 10px 画布、1px 细线，最大化/还原带圆角；
// GNOME 为 16px 网格上的符号图形（2px 描边/填充）；
// KDE Breeze / XFCE / Cinnamon 各为 16px 符号图形；
// Linux 未识别桌面回退为 12px 细线图形（类 Win11）；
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

	//go:embed kde-min.svg
	kdeMinSVG string
	//go:embed kde-max.svg
	kdeMaxSVG string
	//go:embed kde-restore.svg
	kdeRestoreSVG string
	//go:embed kde-close.svg
	kdeCloseSVG string

	//go:embed xfce-min.svg
	xfceMinSVG string
	//go:embed xfce-max.svg
	xfceMaxSVG string
	//go:embed xfce-restore.svg
	xfceRestoreSVG string
	//go:embed xfce-close.svg
	xfceCloseSVG string

	//go:embed cinnamon-min.svg
	cinnamonMinSVG string
	//go:embed cinnamon-max.svg
	cinnamonMaxSVG string
	//go:embed cinnamon-restore.svg
	cinnamonRestoreSVG string
	//go:embed cinnamon-close.svg
	cinnamonCloseSVG string

	//go:embed generic-min.svg
	genericMinSVG string
	//go:embed generic-max.svg
	genericMaxSVG string
	//go:embed generic-restore.svg
	genericRestoreSVG string
	//go:embed generic-close.svg
	genericCloseSVG string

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

// CaptionKDEMinimizeIcon 绘制 KDE Breeze 样式的最小化图标。
func CaptionKDEMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(kdeMinSVG, cfg.Size, cfg.Color)
}

// CaptionKDEMaximizeIcon 绘制 KDE Breeze 样式的最大化图标。
func CaptionKDEMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(kdeMaxSVG, cfg.Size, cfg.Color)
}

// CaptionKDERestoreIcon 绘制 KDE Breeze 样式的还原图标。
func CaptionKDERestoreIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(kdeRestoreSVG, cfg.Size, cfg.Color)
}

// CaptionKDECloseIcon 绘制 KDE Breeze 样式的关闭图标。
func CaptionKDECloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(kdeCloseSVG, cfg.Size, cfg.Color)
}

// CaptionXFCEMinimizeIcon 绘制 XFCE Xfwm4 样式的最小化图标。
func CaptionXFCEMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(xfceMinSVG, cfg.Size, cfg.Color)
}

// CaptionXFCEMaximizeIcon 绘制 XFCE Xfwm4 样式的最大化图标。
func CaptionXFCEMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(xfceMaxSVG, cfg.Size, cfg.Color)
}

// CaptionXFCERestoreIcon 绘制 XFCE Xfwm4 样式的还原图标。
func CaptionXFCERestoreIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(xfceRestoreSVG, cfg.Size, cfg.Color)
}

// CaptionXFCECloseIcon 绘制 XFCE Xfwm4 样式的关闭图标。
func CaptionXFCECloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(xfceCloseSVG, cfg.Size, cfg.Color)
}

// CaptionCinnamonMinimizeIcon 绘制 Cinnamon Mint-Y 样式的最小化图标。
func CaptionCinnamonMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(cinnamonMinSVG, cfg.Size, cfg.Color)
}

// CaptionCinnamonMaximizeIcon 绘制 Cinnamon Mint-Y 样式的最大化图标。
func CaptionCinnamonMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(cinnamonMaxSVG, cfg.Size, cfg.Color)
}

// CaptionCinnamonRestoreIcon 绘制 Cinnamon Mint-Y 样式的还原图标。
func CaptionCinnamonRestoreIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(cinnamonRestoreSVG, cfg.Size, cfg.Color)
}

// CaptionCinnamonCloseIcon 绘制 Cinnamon Mint-Y 样式的关闭图标。
func CaptionCinnamonCloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(cinnamonCloseSVG, cfg.Size, cfg.Color)
}

// CaptionGenericMinimizeIcon 绘制 Linux 未识别桌面回退样式（类 Win11）的最小化图标。
func CaptionGenericMinimizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(genericMinSVG, cfg.Size, cfg.Color)
}

// CaptionGenericMaximizeIcon 绘制 Linux 未识别桌面回退样式（类 Win11）的最大化图标。
func CaptionGenericMaximizeIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(genericMaxSVG, cfg.Size, cfg.Color)
}

// CaptionGenericRestoreIcon 绘制 Linux 未识别桌面回退样式（类 Win11）的还原图标。
func CaptionGenericRestoreIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(genericRestoreSVG, cfg.Size, cfg.Color)
}

// CaptionGenericCloseIcon 绘制 Linux 未识别桌面回退样式（类 Win11）的关闭图标。
func CaptionGenericCloseIcon(cfg CaptionIconCfg) gui.View {
	return svgIcon(genericCloseSVG, cfg.Size, cfg.Color)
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
