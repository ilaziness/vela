package session

import (
	"fmt"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-term/term"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/keybind"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

// paneCell renders one slot of a session tab: the terminal, a
// reconnect prompt, or an empty dial target. The frame registers its
// absolute rect every frame so a tab-chip drag can hit-test it, and
// marks the active pane with an accent border when the tab is split.
func paneCell(w *gui.Window, ctrl *app.Controller, tab *app.Tab, idx int) gui.View {
	th := gui.CurrentTheme()
	tab.EnsurePanes()
	if idx < 0 || idx >= len(tab.Panes) {
		return gui.Label(i18n.T("shell.session.none"), th.TextStyleBody)
	}
	p := tab.Panes[idx]
	tabID := tab.ID // captured: *Tab dangles after st.Tabs reallocates

	var body gui.View
	switch {
	case p.SessID != "":
		tm := ctrl.TermFor(p.SessID)
		if tm == nil {
			// SessID without a term is a broken invariant, not a disconnect.
			body = gui.Label(i18n.T("shell.session.term_not_ready"), th.TextStyleBody)
			break
		}
		termView := tm.View(w)
		if p.ExecEnded {
			body = gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing: gui.FillFill,
				Content: []gui.View{
					gui.Row(layout.Flush(gui.ContainerCfg{
						ID:      fmt.Sprintf("pane-exec-ended-%s-%d", tabID, idx),
						Sizing:  gui.FillFit,
						Padding: gui.NewPadding(6, 8, 6, 8),
						Color:   th.ColorPanel,
						Content: []gui.View{
							gui.Text(gui.TextCfg{
								Text:      i18n.T("docker.exec_ended"),
								TextStyle: th.TextStyleSecondary,
								Sizing:    gui.FillFit,
							}),
						},
					})),
					termView,
				},
			}))
		} else {
			body = gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFill,
				Content: []gui.View{termView},
			}))
		}
	case p.Status == app.TabStatusDisconnected:
		body = paneReconnectView(w, ctrl, tab, idx)
	case p.Status == app.TabStatusConnecting:
		body = centeredLabel(th, i18n.T("shell.session.connecting"))
	default:
		body = emptyPaneView(w, ctrl, tabID, idx)
	}

	cellID := paneCellID(tabID, idx)
	// Every cell keeps a 1px border so switching the active pane never
	// shifts layout; only the active pane (in a split) or the current
	// drag-drop target paints it, in the accent color.
	st := gui.State[app.State](w)
	dragHover := st.DragPane.SrcTabID != "" &&
		st.DragPane.HoverTabID == tabID && st.DragPane.HoverPane == idx
	borderColor := gui.ColorTransparent
	if (len(tab.Panes) > 1 && idx == tab.ActivePane) || dragHover {
		borderColor = th.ColorAccent
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:          cellID,
		Sizing:      gui.FillFill,
		Color:       th.ColorBackground,
		ColorBorder: borderColor,
		SizeBorder:  gui.BorderPx(1),
		AmendLayout: func(ctx gui.EventCtx) {
			if ctx.Layout == nil || ctx.Layout.Shape == nil {
				return
			}
			sh := ctx.Layout.Shape
			st := gui.State[app.State](ctx.Window)
			if st.PaneRects == nil {
				st.PaneRects = make(map[string]app.PaneRect)
			}
			st.PaneRects[fmt.Sprintf("%s#%d", tabID, idx)] = app.PaneRect{
				X: sh.X, Y: sh.Y, W: sh.Width, H: sh.Height,
			}
		},
		Content: []gui.View{paneMenu(w, ctrl, tab, idx, p, body)},
	}))
}

// centeredLabel fills its parent with one centered line of text.
func centeredLabel(th gui.Theme, text string) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		Content: []gui.View{gui.Label(text, th.TextStyleSecondary)},
	}))
}

// emptyPaneView is the dial target shown in an idle slot: a hint plus
// a click that makes it the active pane.
func emptyPaneView(w *gui.Window, ctrl *app.Controller, tabID string, idx int) gui.View {
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing: gui.FillFill,
		HAlign: gui.HAlignCenter,
		VAlign: gui.VAlignMiddle,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.SetActivePane(ctx.Window, tabID, idx)
		},
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      i18n.T("pane.empty_title"),
				TextStyle: th.TextStyleBody,
			}),
			gui.Text(gui.TextCfg{
				Text:      i18n.T("pane.empty_hint"),
				TextStyle: th.TextStyleSecondary,
			}),
		},
	}))
}

// paneMenu wraps a pane cell in a right-click context menu. Live
// terminals get copy/paste/find/record (a replay gets no paste or record);
// every cell gets the pane layout actions.
func paneMenu(w *gui.Window, ctrl *app.Controller, tab *app.Tab, idx int, p app.Pane, body gui.View) gui.View {
	items := paneLayoutMenuItems(ctrl, tab, idx)
	if p.SessID != "" {
		if tm := ctrl.TermFor(p.SessID); tm != nil {
			top := termMenuItems(ctrl, p.SessID, tm,
				app.IsReplayProtocol(p.Protocol), tm.Recording(), ctrl.KeybindKeys)
			items = append(top, items...)
		}
	}
	return gui.ContextMenu(w, gui.ContextMenuCfg{
		ID:      "term-ctx-" + paneCellID(tab.ID, idx),
		Sizing:  gui.FillFill,
		Padding: gui.PaddingNone,
		Items:   items,
		Content: []gui.View{body},
	})
}

// termMenuItems builds the terminal-action entries (copy/paste/find/record)
// that sit above the pane layout group. Each item appends its current
// shortcut in parentheses via keys; a nil/empty lookup hides the hint.
// Closures only fire on click, so tests can pass nil tm/ctrl.
func termMenuItems(ctrl *app.Controller, sessID string, tm *term.Term, replay, recording bool, keys func(string) string) []gui.MenuItemCfg {
	hint := func(action string) string {
		if keys == nil {
			return ""
		}
		if s := keys(action); s != "" {
			return " (" + s + ")"
		}
		return ""
	}
	top := []gui.MenuItemCfg{
		{ID: "copy", Text: i18n.T("common.copy") + hint(keybind.TerminalCopy), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
			tm.RunAction(term.ActionCopy, ctx.Window)
		}},
	}
	if !replay {
		top = append(top, gui.MenuItemCfg{ID: "paste", Text: i18n.T("terminal.paste") + hint(keybind.TerminalPaste), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
			tm.RunAction(term.ActionPaste, ctx.Window)
		}})
	}
	top = append(top, gui.MenuItemCfg{ID: "find", Text: i18n.T("terminal.find") + hint(keybind.TerminalFind), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
		tm.RunAction(term.ActionFind, ctx.Window)
	}})
	if replay {
		top = append(top, gui.MenuSeparator())
	} else {
		recordText := i18n.T("terminal.start_logging")
		if recording {
			recordText = i18n.T("terminal.stop_logging")
		}
		top = append(top,
			gui.MenuSeparator(),
			gui.MenuItemCfg{ID: "record", Text: recordText + hint(keybind.TerminalToggleLog), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
				ctrl.ToggleSessionRecording(ctx.Window, sessID)
			}},
			gui.MenuSeparator(),
		)
	}
	return top
}

// paneLayoutMenuItems is the split/layout group shared by every pane
// cell's context menu. Items that would be no-ops in the current
// state are omitted: the active layout's own split entry, even/single
// on a single-pane tab, and close on an already-empty slot.
func paneLayoutMenuItems(ctrl *app.Controller, tab *app.Tab, idx int) []gui.MenuItemCfg {
	tabID := tab.ID
	tab.EnsurePanes()
	single := tab.Layout == app.LayoutSingle
	paneEmpty := idx >= len(tab.Panes) ||
		(tab.Panes[idx].SessID == "" && tab.Panes[idx].Status == app.TabStatusIdle)

	item := func(id, key string, lay app.PaneLayout) gui.MenuItemCfg {
		return gui.MenuItemCfg{ID: id, Text: i18n.T(key), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.SetPaneLayout(ctx.Window, tabID, lay)
		}}
	}
	var splits []gui.MenuItemCfg
	if tab.Layout != app.LayoutSplitH {
		splits = append(splits, item("split-h", "pane.split_h", app.LayoutSplitH))
	}
	if tab.Layout != app.LayoutSplitV {
		splits = append(splits, item("split-v", "pane.split_v", app.LayoutSplitV))
	}
	if tab.Layout != app.LayoutGrid2x2 {
		splits = append(splits, item("grid", "pane.grid", app.LayoutGrid2x2))
	}

	var mid []gui.MenuItemCfg
	if !single {
		mid = append(mid, gui.MenuItemCfg{ID: "even", Text: i18n.T("pane.even"), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.EvenPaneRatios(ctx.Window, tabID)
		}})
	}
	if !paneEmpty && !single {
		mid = append(mid, gui.MenuItemCfg{ID: "close-pane", Text: i18n.T("pane.close"), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.ClosePane(ctx.Window, tabID, idx)
		}})
	}

	var last []gui.MenuItemCfg
	if !single {
		last = append(last, gui.MenuItemCfg{ID: "single", Text: i18n.T("pane.single"), Action: func(_ *gui.MenuItemCfg, ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.CollapseToSingle(ctx.Window, tabID, idx)
		}})
	}

	var items []gui.MenuItemCfg
	for _, g := range [][]gui.MenuItemCfg{splits, mid, last} {
		if len(g) == 0 {
			continue
		}
		if len(items) > 0 {
			items = append(items, gui.MenuSeparator())
		}
		items = append(items, g...)
	}
	return items
}
