package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// KDE Plasma Breeze trailing caption: 16px symbolic glyphs in 32px hit
// cells with a 28px circular hover disc; close hovers on Breeze's red
// with a white glyph.
const (
	kdeControlWidth float32 = 32
	kdeIconSize     float32 = 16
	kdeHoverDisc    float32 = 28
	kdeCloseHover   int     = 0xDA4453
	kdeCloseArmed   int     = 0xC0392B
)

func drawKDE(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{Size: kdeIconSize, Color: th.TextStyleIconSmall.Color}
	closeHoverCfg := iconCfg
	closeHoverCfg.Color = gui.RGB(255, 255, 255)

	maxIcon := icons.CaptionKDEMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionKDERestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "chrome-controls",
		Sizing:  gui.FitFill,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			captionHit(captionCell{
				ID: "chrome-min", Label: minimizeLabel(), Width: kdeControlWidth,
				Hover: th.ColorHover, HoverDisc: kdeHoverDisc,
				Face: icons.CaptionKDEMinimizeIcon(iconCfg), OnClick: onMinimize,
			}),
			captionHit(captionCell{
				ID: "chrome-max", Label: maximizeLabel(w), Width: kdeControlWidth,
				Hover: th.ColorHover, HoverDisc: kdeHoverDisc,
				Face: maxIcon, OnClick: onMaximize,
			}),
			captionHit(captionCell{
				ID: "chrome-close", Label: closeLabel(), Width: kdeControlWidth,
				Hover: gui.Hex(kdeCloseHover), Armed: gui.Hex(kdeCloseArmed),
				HoverDisc: kdeHoverDisc,
				Face:      icons.CaptionKDECloseIcon(iconCfg),
				HoverFace: icons.CaptionKDECloseIcon(closeHoverCfg),
				OnClick:   onClose,
			}),
		},
	}))
}
