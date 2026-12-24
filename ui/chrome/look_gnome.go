package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// GNOME-inspired trailing symbolic caption metrics.
// File is look_gnome.go (not *_linux.go) so all GOOS compile every look.
const (
	linuxControlWidth float32 = 36
	linuxIconSize     float32 = 16
)

func drawLinux(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{
		Size:  linuxIconSize,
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
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			captionHit("chrome-min", minimizeLabel(), linuxControlWidth,
				th.ColorHover, gui.Color{}, gui.RadiusSmall,
				icons.CaptionGnomeMinimizeIcon(iconCfg), nil, onMinimize),
			captionHit("chrome-max", maximizeLabel(w), linuxControlWidth,
				th.ColorHover, gui.Color{}, gui.RadiusSmall,
				maxIcon, nil, onMaximize),
			captionHit("chrome-close", closeLabel(), linuxControlWidth,
				th.ColorErrorSubtle, gui.Color{}, gui.RadiusSmall,
				icons.CaptionGnomeCloseIcon(iconCfg), nil, onClose),
		},
	}))
}
