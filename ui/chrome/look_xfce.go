package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// XFCE Xfwm4 trailing caption: 16px flat line glyphs in 32px cells with
// a small-radius flat hover; close hovers on GTK's destructive red.
const (
	xfceControlWidth float32 = 32
	xfceIconSize     float32 = 16
	xfceCloseHover   int     = 0xE01B24
	xfceCloseArmed   int     = 0xC01A20
)

func drawXFCE(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{Size: xfceIconSize, Color: th.TextStyleIconSmall.Color}
	closeHoverCfg := iconCfg
	closeHoverCfg.Color = gui.RGB(255, 255, 255)

	maxIcon := icons.CaptionXFCEMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionXFCERestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "chrome-controls",
		Sizing:  gui.FitFill,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			captionHit(captionCell{
				ID: "chrome-min", Label: minimizeLabel(), Width: xfceControlWidth,
				Hover: th.ColorHover, Radius: gui.RadiusSmall,
				Face: icons.CaptionXFCEMinimizeIcon(iconCfg), OnClick: onMinimize,
			}),
			captionHit(captionCell{
				ID: "chrome-max", Label: maximizeLabel(w), Width: xfceControlWidth,
				Hover: th.ColorHover, Radius: gui.RadiusSmall,
				Face: maxIcon, OnClick: onMaximize,
			}),
			captionHit(captionCell{
				ID: "chrome-close", Label: closeLabel(), Width: xfceControlWidth,
				Hover: gui.Hex(xfceCloseHover), Armed: gui.Hex(xfceCloseArmed), Radius: gui.RadiusSmall,
				Face:      icons.CaptionXFCECloseIcon(iconCfg),
				HoverFace: icons.CaptionXFCECloseIcon(closeHoverCfg),
				OnClick:   onClose,
			}),
		},
	}))
}
