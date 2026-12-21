package layout

import "github.com/go-gui-org/go-gui/gui"

// NavButtonCfg configures one row of a side menu (settings / toolbox).
// The row is a ghost button stretched across the menu width, left
// aligned, with the active item filled by the theme's ColorActive.
type NavButtonCfg struct {
	ID     string
	Active bool
	// Label is a plain text row. Content replaces it for rows that need
	// a leading icon.
	Label   string
	Content []gui.View
	OnClick func(gui.EventCtx)
}

// NavButton builds one side-menu row. The row is a pure mouse target:
// keeping it focusable would leave an accent focus ring around the
// clicked item.
func NavButton(cfg NavButtonCfg) gui.View {
	bg := gui.Color{}
	if cfg.Active {
		bg = gui.CurrentTheme().ColorActive
	}
	btn := gui.ButtonCfg{
		ID:            cfg.ID,
		Variant:       gui.ButtonGhost,
		Sizing:        gui.FillFit,
		Color:         bg,
		HAlign:        gui.Some(gui.HAlignStart),
		FocusDisabled: true,
		OnClick:       cfg.OnClick,
	}
	if cfg.Content != nil {
		btn.Content = cfg.Content
	} else {
		btn.Label = cfg.Label
	}
	return gui.Button(btn)
}
