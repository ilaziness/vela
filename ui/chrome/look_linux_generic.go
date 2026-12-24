package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// Generic Linux fallback for unrecognized desktops: Win11-like thin-line
// glyphs, but with Linux-side metrics and theme-driven hover colors
// instead of Windows' 46px flat cells and fixed red close hover.
const (
	linuxGenericControlWidth float32 = 36
	linuxGenericIconSize     float32 = 12
)

func drawLinuxGeneric(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{Size: linuxGenericIconSize, Color: th.TextStyleIconSmall.Color}

	maxIcon := icons.CaptionGenericMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionGenericRestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "chrome-controls",
		Sizing:  gui.FitFill,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			captionHit(captionCell{
				ID: "chrome-min", Label: minimizeLabel(), Width: linuxGenericControlWidth,
				Hover: th.ColorHover, Radius: gui.RadiusSmall,
				Face: icons.CaptionGenericMinimizeIcon(iconCfg), OnClick: onMinimize,
			}),
			captionHit(captionCell{
				ID: "chrome-max", Label: maximizeLabel(w), Width: linuxGenericControlWidth,
				Hover: th.ColorHover, Radius: gui.RadiusSmall,
				Face: maxIcon, OnClick: onMaximize,
			}),
			captionHit(captionCell{
				ID: "chrome-close", Label: closeLabel(), Width: linuxGenericControlWidth,
				Hover: th.ColorErrorSubtle, Radius: gui.RadiusSmall,
				Face: icons.CaptionGenericCloseIcon(iconCfg), OnClick: onClose,
			}),
		},
	}))
}
