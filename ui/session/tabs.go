package session

import (
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/chrome"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	// tabTitleMaxWidth caps one tab label. Session titles are
	// user@host:port and easily run long, so the chip is kept narrow and
	// the full title is available in the hover tooltip.
	tabTitleMaxWidth float32 = 120
	// tabTitlePadL/R mirror the title button padding below; the ellipsis
	// budget must subtract them because MaxWidth is a border-box width.
	tabTitlePadL float32 = 6
	tabTitlePadR float32 = 2
	// The visible label→close gap is tabTitlePadR + tabClosePadL. Only
	// those two are tight; the close button gets its full-chip height from
	// Sizing: FitFill, so no vertical padding is needed.
	tabClosePadL float32 = 2
	tabClosePadR float32 = 6

	tabDotSize   float32 = 8
	tabDotRadius float32 = tabDotSize / 2

	// tabChipIDPrefix marks one chip in the layout tree.
	tabChipIDPrefix = "tab-chip-"
	tabAddBtnID     = "tab-add"
	tabTriggerID    = "tab-overflow-trigger"
	// tabTriggerWidthFallback reserves the ⋮ slot before it has ever been
	// drawn, so the first overflowing frame does not count one chip too many.
	tabTriggerWidthFallback float32 = 28
	// tabMenuItemMaxWidth caps one label in the hidden-tab dropdown.
	tabMenuItemMaxWidth float32 = 220
	// tabMenuItemMaxHeight caps the dropdown's list of hidden tabs.
	tabMenuItemMaxHeight float32 = 360
)

// tabTitleBudget is the text width available inside one tab label.
const tabTitleBudget = tabTitleMaxWidth - tabTitlePadL - tabTitlePadR

// TabBar is flush to the top of the main pane.
// Tips use layout.Tip on hover — not WithTooltip (wrapper forces theme padding).
//
// When the window was created frameless (general.frameless), the bar
// doubles as the title strip: chrome.PlaceInRow adds the caption
// cluster (leading or trailing by GOOS style) and empty areas drag
// the window / double-click maximize. Interactive children (chips,
// buttons) consume their own presses, so they never start a drag.
func TabBar(w *gui.Window, ctrl *app.Controller) gui.View {
	st := gui.State[app.State](w)
	th := gui.CurrentTheme()
	// at is the first chip that does not fit, measured in the last layout.
	// Until the first measurement lands every chip is drawn (the strip
	// clips), and a bar too narrow for even one chip still shows the first
	// so the active tab never vanishes behind the ⋮ alone.
	at := st.TabOverflowAt
	if st.TabBarMetrics.Available <= 0 || at > len(st.Tabs) {
		at = len(st.Tabs)
	}
	if at < 1 && len(st.Tabs) > 0 {
		at = 1
	}

	items := make([]gui.View, 0, len(st.Tabs)+2)
	for i, t := range st.Tabs {
		if i >= at {
			// Hidden chips are not built at all; the bar keeps their last
			// measured width so the next frame can tell when they fit.
			break
		}
		items = append(items, tabChip(w, th, t, t.ID == st.ActiveTab, ctrl))
	}
	if at < len(st.Tabs) {
		items = append(items, tabOverflowTrigger(w, st, ctrl, at))
	}
	items = append(items, tabAddBtn(ctrl))

	// The add button follows the last chip (or the ⋮) as it always has; the
	// strip fills the bar so the caption cluster keeps the far right and
	// free space drags the window. Clip keeps the pre-measurement frame,
	// where every chip is drawn, from painting over that cluster.
	content := []gui.View{gui.Row(layout.Flush(gui.ContainerCfg{
		ID:           "session-tabs-strip",
		Sizing:       gui.FillFit,
		VAlign:       gui.VAlignMiddle,
		Clip:         true,
		ClipContents: true,
		Content:      items,
		AmendLayout:  noteTabBarMetrics,
	}))}

	cfg := layout.Flush(gui.ContainerCfg{
		ID:      "session-tabs",
		Sizing:  gui.FillFit,
		Color:   th.ColorPanel,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.NoSpacing,
		Content: content,
	})
	if st.Frameless {
		// Tight placement: the strip fills the bar itself, so the caption
		// cluster's usual trailing spacer would take half the width away
		// from the tabs.
		cfg.Content = chrome.PlaceInRowTight(w, content)
		cfg.OnMouseDown = func(ctx gui.EventCtx) {
			chrome.DragOrToggle(ctx, &st.BarClicks)
		}
	}
	return gui.Row(cfg)
}

// noteTabBarMetrics measures the bar for the next frame and picks the
// hidden set. go-gui's own overflow pass sizes its container in an earlier
// pass than the one a splitter pane pins, so inside a pane it can decide
// against a stale width; the bar therefore lays its own chips out from
// these numbers.
func noteTabBarMetrics(ctx gui.EventCtx) {
	st := gui.State[app.State](ctx.Window)
	if st == nil || ctx.Layout == nil {
		return
	}
	m := &st.TabBarMetrics
	if m.Chips == nil {
		m.Chips = make(map[string]float32, len(st.Tabs))
	}
	var addW float32
	var walk func(ly *gui.Layout, depth int)
	walk = func(ly *gui.Layout, depth int) {
		if ly == nil || ly.Shape == nil || depth > 6 {
			return
		}
		switch id := ly.Shape.ID; {
		case id == tabAddBtnID:
			addW = ly.Shape.Width
		case id == tabTriggerID+"-wrap":
			m.Trigger = ly.Shape.Width
		case strings.HasPrefix(id, tabChipIDPrefix):
			// Only drawn chips are in the tree; a hidden one keeps the
			// width it had when it last fit.
			if _, ok := m.Chips[id]; !ok {
				m.Chips[id] = ly.Shape.Width
			} else if ly.Shape.Width > 0 {
				m.Chips[id] = ly.Shape.Width
			}
		}
		for i := range ly.Children {
			walk(&ly.Children[i], depth+1)
		}
	}
	walk(ctx.Layout, 0)
	// The chips may use whatever the add button leaves.
	m.Available = ctx.Layout.Shape.Width - addW
	m.Count = len(st.Tabs)
	at := tabVisibleCount(st.Tabs, m)
	// The bar always shows the active tab: a newly opened one, or a pick from
	// the ⋮ menu, takes the last visible slot and the chip it replaces moves
	// to the end of the list (the end of the menu). If the promoted chip does
	// not fit either, the order is restored so two frames cannot keep trading
	// places. This is also the only path that catches a tab which caused the
	// overflow itself: the click that opened it saw the previous layout.
	if active := st.IndexOfTab(st.ActiveTab); at > 0 && at < len(st.Tabs) && active >= at {
		st.SwapTabs(at-1, active)
		if next := tabVisibleCount(st.Tabs, m); next < at {
			st.SwapTabs(at-1, active)
		} else {
			at = next
		}
	}
	st.TabOverflowAt = at
	if at >= len(st.Tabs) {
		st.TabOverflowOpen = false
	}
	// Widths of closed tabs would otherwise stay cached forever.
	if len(m.Chips) > len(st.Tabs) {
		for id := range m.Chips {
			if st.IndexOfTab(strings.TrimPrefix(id, tabChipIDPrefix)) < 0 {
				delete(m.Chips, id)
			}
		}
	}
}

// tabVisibleCount is the longest prefix of chips that fits, mirroring how
// the bar draws them: every chip but the last must also leave room for the
// ⋮ that follows when something is hidden.
func tabVisibleCount(tabs []app.Tab, m *app.TabBarMetrics) int {
	trigger := m.Trigger
	if trigger <= 0 {
		trigger = tabTriggerWidthFallback
	}
	var used float32
	for i, t := range tabs {
		w := m.Chips[tabChipIDPrefix+t.ID]
		if i == len(tabs)-1 {
			if used+w <= m.Available {
				return len(tabs)
			}
			return i
		}
		if used+w+trigger > m.Available {
			return i
		}
		used += w
	}
	return len(tabs)
}

// tabFullTitle is the chip label and the dropdown label of a tab.
func tabFullTitle(tab app.Tab) string {
	if tab.Kind == app.TabConnect {
		return i18n.T("shell.tab.new_connection")
	}
	return tab.Title
}

// tabChip is one dot+title+close unit sharing a single fill so they read
// as one tab, not adjacent ghost buttons.
func tabChip(w *gui.Window, th gui.Theme, tab app.Tab, active bool, ctrl *app.Controller) gui.View {
	fullTitle := tabFullTitle(tab)
	// go-gui has no text-overflow: ellipsis. Shorten the label ourselves
	// and measure with the style Button renders its label with, so the
	// drawn text cannot spill into the neighbouring chip.
	label := layout.Ellipsize(fullTitle, tabTitleBudget, func(s string) float32 {
		return w.TextWidth(s, gui.DefaultTextStyle)
	})

	clear := gui.Flat(gui.ColorTransparent)
	chipID := tabChipIDPrefix + tab.ID

	return gui.Interactive(chipID, func(is gui.InteractionState) gui.View {
		bg := gui.Color{}
		switch {
		case active:
			bg = th.ColorActive
		case is.Hovered:
			bg = th.ColorHover
		}

		views := []gui.View{
			gui.Row(layout.Flush(gui.ContainerCfg{
				Sizing:       gui.FillFit,
				Color:        bg,
				Radius:       gui.RadiusSmall,
				VAlign:       gui.VAlignMiddle,
				Spacing:      gui.NoSpacing,
				Padding:      gui.NewPadding(0, 0, 0, 8),
				Clip:         true,
				ClipContents: true,
				Content: []gui.View{
					tabDragHandle(w, th, tab, ctrl),
					statusDot(th, tab),
					gui.Button(gui.ButtonCfg{
						ID:            "tab-" + tab.ID,
						Variant:       gui.ButtonGhost,
						Label:         label,
						Colors:        clear,
						Radius:        gui.NoRadius,
						SizeBorder:    gui.NoBorder,
						Padding:       gui.NewPadding(6, tabTitlePadR, 6, tabTitlePadL),
						MaxWidth:      tabTitleMaxWidth,
						FocusDisabled: true,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							ctrl.ActivateTab(ctx.Window, tab.ID)
						},
					}),
					gui.Button(gui.ButtonCfg{
						ID:         "tab-close-" + tab.ID,
						Variant:    gui.ButtonGhost,
						Colors:     clear,
						Radius:     gui.NoRadius,
						SizeBorder: gui.NoBorder,
						// FitFill stretches the X to the chip's full height so
						// the tight padding does not shrink its hit area.
						Sizing:        gui.FitFill,
						Padding:       gui.NewPadding(0, tabClosePadR, 0, tabClosePadL),
						FocusDisabled: true,
						Content: []gui.View{
							gui.Text(gui.TextCfg{
								Text:      gui.IconClose,
								TextStyle: th.TextStyleIconSmall,
							}),
						},
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							ctrl.CloseTab(ctx.Window, tab.ID)
						},
					}),
				},
			})),
		}
		if is.Hovered {
			// Tooltip keeps the full title even though the label clipped.
			views = append(views, tabTip("tab-tip-"+tab.ID, fullTitle))
		}
		return gui.Column(layout.Flush(gui.ContainerCfg{
			ID:      chipID,
			Sizing:  gui.FitFit,
			Content: views,
		}))
	})
}

// statusDot is the colour-only connection indicator in front of the title.
func statusDot(th gui.Theme, tab app.Tab) gui.View {
	return gui.Rectangle(gui.RectangleCfg{
		ID:     "tab-dot-" + tab.ID,
		Sizing: gui.FixedFixed,
		Width:  tabDotSize,
		Height: tabDotSize,
		Radius: tabDotRadius,
		Color:  dotColor(th, tab.Status),
	})
}

func dotColor(th gui.Theme, st app.TabStatus) gui.Color {
	switch st {
	case app.TabStatusConnecting:
		return th.TextStyleWarning.Color
	case app.TabStatusConnected:
		return th.TextStyleSuccess.Color
	case app.TabStatusDisconnected:
		return th.TextStyleError.Color
	default:
		// Idle: the muted "not connected" grey from the theme.
		return th.TextStyleSecondary.Color
	}
}

// tabAddBtn opens a connection form. It is always the last item of the
// strip, right after the last chip or the ⋮, so it never moves into the menu.
func tabAddBtn(ctrl *app.Controller) gui.View {
	return tabIconButton(tabAddBtnID, gui.IconPlus, i18n.T("shell.tab.new"),
		func(ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.OpenOrFocusConnectTab(ctx.Window)
		}, nil)
}

// tabOverflowTrigger is the ⋮ button that opens the list of hidden tabs. It
// is built only while the bar hides chips (at < len(tabs)); menu holds the
// dropdown while it is open.
func tabOverflowTrigger(w *gui.Window, st *app.State, ctrl *app.Controller, at int) gui.View {
	open := st.TabOverflowOpen && at < len(st.Tabs)
	tip := i18n.T("shell.tab.more")
	var menu gui.View
	if open {
		// The dropdown hangs right under the button, so its bubble is gone.
		tip = ""
		menu = tabOverflowMenu(w, st, ctrl, at)
	}
	return tabIconButton(tabTriggerID, gui.IconEllipsisV, tip,
		func(ctx gui.EventCtx) {
			ctx.Consume()
			st.TabOverflowOpen = !open
		}, menu)
}

// tabOverflowMenu lists the chips the bar had to hide, starting at at. Picking
// one makes it active; the next layout swaps it into the bar.
func tabOverflowMenu(w *gui.Window, st *app.State, ctrl *app.Controller, at int) gui.View {
	th := gui.CurrentTheme()
	hidden := st.Tabs[at:]
	items := make([]gui.View, 0, len(hidden))
	for _, t := range hidden {
		label := layout.Ellipsize(tabFullTitle(t), tabMenuItemMaxWidth, func(s string) float32 {
			return w.TextWidth(s, gui.DefaultTextStyle)
		})
		items = append(items, gui.Button(gui.ButtonCfg{
			ID:            "tab-overflow-item-" + t.ID,
			Variant:       gui.ButtonGhost,
			Label:         label,
			Sizing:        gui.FillFit,
			Radius:        gui.NoRadius,
			SizeBorder:    gui.NoBorder,
			Padding:       gui.NewPadding(6, 10, 6, 10),
			HAlign:        gui.Some(gui.HAlignStart),
			VAlign:        gui.Some(gui.VAlignMiddle),
			FocusDisabled: true,
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				st.TabOverflowOpen = false
				ctrl.ActivateTab(ctx.Window, t.ID)
			},
		}))
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:          "tab-overflow-menu",
		Sizing:      gui.FitFit,
		Color:       th.ColorPanel,
		ColorBorder: th.ColorBorder,
		SizeBorder:  gui.BorderPx(1),
		Radius:      gui.RadiusSmall,
		Padding:     gui.NewPadding(4, 4, 4, 4),
		Spacing:     gui.SpacingTight,
		// A long list must not run past the window; scroll instead.
		Scrollable:    true,
		ScrollMode:    gui.ScrollVerticalOnly,
		MaxHeight:     tabMenuItemMaxHeight,
		Float:         true,
		FloatAutoFlip: true,
		FloatAnchor:   gui.FloatBottomRight,
		FloatTieOff:   gui.FloatTopRight,
		FloatZIndex:   20,
		Content:       items,
	}))
}

// tabIconButton is one bar icon button: hover fill plus a size tip, with an
// optional floating view (a dropdown menu) stacked under the button. An
// empty tip draws no bubble.
func tabIconButton(id, icon, tip string, onClick func(gui.EventCtx), menu gui.View) gui.View {
	th := gui.CurrentTheme()
	clear := gui.Flat(gui.ColorTransparent)
	wrapID := id + "-wrap"
	return gui.Interactive(wrapID, func(is gui.InteractionState) gui.View {
		bg := gui.Color{}
		if is.Hovered {
			bg = th.ColorHover
		}
		views := []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:            id,
				Variant:       gui.ButtonGhost,
				Colors:        clear,
				Color:         bg,
				Radius:        gui.RadiusSmall,
				SizeBorder:    gui.NoBorder,
				Padding:       gui.NewPadding(6, 10, 6, 10),
				FocusDisabled: true,
				Content: []gui.View{
					gui.Text(gui.TextCfg{
						Text:      icon,
						TextStyle: th.TextStyleIconSmall,
					}),
				},
				OnClick: onClick,
			}),
		}
		if menu != nil {
			views = append(views, menu)
		}
		if is.Hovered && tip != "" {
			views = append(views, tabTip(wrapID+"-tip", tip))
		}
		return gui.Column(layout.Flush(gui.ContainerCfg{
			ID:      wrapID,
			Sizing:  gui.FitFit,
			Content: views,
		}))
	})
}

// tabTip uses the shared layout.Tooltip bubble (theme colors/shadow), not
// WithTooltip's padded wrapper.
func tabTip(id, text string) gui.View {
	return layout.Tooltip(id, text, gui.FloatBottomCenter, gui.FloatTopCenter, -3, -3)
}
