package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// Win11-ish caption metrics and the canonical close hover red.
const (
	winControlWidth float32 = 46
	winCloseHover   int     = 0xE81123
	winCloseArmed   int     = 0xF1707A
	winIconSize     float32 = 10
)

func drawWindows(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{Size: winIconSize, Color: th.TextStyleBody.Color}
	closeHoverCfg := iconCfg
	closeHoverCfg.Color = gui.RGB(255, 255, 255)

	maxIcon := icons.CaptionWinMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionWinRestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:     "chrome-controls",
		Sizing: gui.FitFill,
		VAlign: gui.VAlignMiddle,
		Content: []gui.View{
			captionHit(captionCell{
				ID: "chrome-min", Label: minimizeLabel(), Width: winControlWidth,
				Hover: th.ColorHover, Radius: gui.NoRadius,
				Face: icons.CaptionWinMinimizeIcon(iconCfg), OnClick: onMinimize,
			}),
			captionHit(captionCell{
				ID: "chrome-max", Label: maximizeLabel(w), Width: winControlWidth,
				Hover: th.ColorHover, Radius: gui.NoRadius,
				Face: maxIcon, OnClick: onMaximize,
			}),
			captionHit(captionCell{
				ID: "chrome-close", Label: closeLabel(), Width: winControlWidth,
				Hover: gui.Hex(winCloseHover), Armed: gui.Hex(winCloseArmed), Radius: gui.NoRadius,
				Face:      icons.CaptionWinCloseIcon(iconCfg),
				HoverFace: icons.CaptionWinCloseIcon(closeHoverCfg),
				OnClick:   onClose,
			}),
		},
	}))
}
