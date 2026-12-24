package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// GNOME Adwaita trailing symbolic caption metrics: 16px glyph in a 24px
// circular hover disc (4px image padding), 34px hit cells and 3px spacing.
// Adwaita uses the same hover color for every control, including close.
// File is look_gnome.go (not *_linux.go) so all GOOS compile every look.
const (
	gnomeControlWidth float32 = 34
	gnomeIconSize     float32 = 16
	gnomeHoverDisc    float32 = 24
)

func drawGNOME(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{
		Size:  gnomeIconSize,
		Color: th.TextStyleIconSmall.Color,
	}

	maxIcon := icons.CaptionGnomeMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionGnomeRestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "chrome-controls",
		Sizing:  gui.FitFill,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingPx(3),
		Content: []gui.View{
			captionHit(captionCell{
				ID: "chrome-min", Label: minimizeLabel(), Width: gnomeControlWidth,
				Hover: th.ColorHover, HoverDisc: gnomeHoverDisc,
				Face: icons.CaptionGnomeMinimizeIcon(iconCfg), OnClick: onMinimize,
			}),
			captionHit(captionCell{
				ID: "chrome-max", Label: maximizeLabel(w), Width: gnomeControlWidth,
				Hover: th.ColorHover, HoverDisc: gnomeHoverDisc,
				Face: maxIcon, OnClick: onMaximize,
			}),
			captionHit(captionCell{
				ID: "chrome-close", Label: closeLabel(), Width: gnomeControlWidth,
				Hover: th.ColorHover, HoverDisc: gnomeHoverDisc,
				Face: icons.CaptionGnomeCloseIcon(iconCfg), OnClick: onClose,
			}),
		},
	}))
}
