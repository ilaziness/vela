// Package sftpui renders the native SFTP file panel that overlays the
// terminal stage of an SSH session tab. It is a pure view layer: all
// backend work goes through *app.Controller methods.
package sftpui

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

// collapseOverhead is the width the dual-pane layout spends on chrome
// the remote pane does not span: the transfer column and the two 1px
// dividers. Collapsed mode keeps the remote pane at its dual-pane
// width, so this is what the stage loses twice over. The panel adds no
// padding of its own — both layouts span the stage edge to edge, so
// toggling the local pane never changes the surface the panes sit on.
const collapseOverhead float32 = transferColWidth + 2

// CollapseOverhead reports the dual-pane chrome width that the collapsed
// panel leaves out, so the shell can size the collapsed panel to the
// remote pane's dual-pane width.
func CollapseOverhead() float32 { return collapseOverhead }

// View builds the full-panel overlay. It must be placed as the top
// layer of a gui.Stack covering only the terminal stage.
func View(w *gui.Window, ctrl *app.Controller, tab *app.Tab) gui.View {
	sessID := tab.SessID
	s := ctrl.SFTPStateFor(w, sessID)
	th := gui.CurrentTheme()

	var body gui.View
	switch {
	case s == nil:
		body = panelLoadingView()
	case s.Status == app.SFTPLoading && len(s.RemoteEntries) == 0 && len(s.LocalEntries) == 0:
		body = panelLoadingView()
	case s.Status == app.SFTPError && len(s.RemoteEntries) == 0:
		body = gui.Column(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			VAlign:  gui.VAlignMiddle,
			HAlign:  gui.HAlignCenter,
			Spacing: gui.SpacingMedium,
			Content: []gui.View{
				gui.Text(gui.TextCfg{Text: s.Err, TextStyle: th.TextStyleError}),
				gui.Button(gui.ButtonCfg{
					ID:      "sftp-retry",
					Label:   i18n.T("common.retry"),
					Variant: gui.ButtonSecondary,
					OnClick: func(ctx gui.EventCtx) {
						ctx.Consume()
						s.Status = app.SFTPLoading
						s.Err = ""
						ctrl.OpenSFTP(ctx.Window, tab.ID)
					},
				}),
			},
		})
	default:
		body = panesRow(w, ctrl, tab, s)
	}

	// The panel spans the stage edge to edge in both layouts: no inner
	// padding, and the pane surface color so no darker frame shows
	// around the panes. Padding only in dual-pane made the surface
	// inset when expanded but flush when collapsed, which read as a
	// jump on toggle.
	return gui.Column(layout.Flush(gui.ContainerCfg{
		// Focusable so OpenSFTP can park keyboard focus here (Escape
		// closes the panel); app.SFTPPanelID is the contract.
		ID:           app.SFTPPanelID,
		Focusable:    true,
		Sizing:       gui.FillFill,
		Color:        th.ColorPanel,
		Padding:      gui.PaddingNone,
		Clip:         true,
		ClipContents: true,
		OnAnyClick:   swallowUnhandled,
		OnMouseDown:  swallowUnhandled,
		OnMouseUp:    swallowUnhandled,
		OnMouseMove:  swallowUnhandled,
		OnChar:       swallowUnhandled,
		OnKeyDown:    func(ctx gui.EventCtx) { panelKey(ctx, ctrl, tab) },
		OnKeyUp:      swallowUnhandled,
		Content: []gui.View{
			body,
		},
	}))
}

// swallowUnhandled eats events no child claimed so nothing leaks
// toward the terminal layer or shell chrome.
func swallowUnhandled(ctx gui.EventCtx) {
	if !ctx.Handled() {
		ctx.Consume()
	}
}

const (
	// busyScrimOpacity dims the pane content behind a loading overlay.
	busyScrimOpacity float32 = 0.6
	// loadingSpinnerSize is the spinner size shared by the first-load
	// panel and the per-pane overlay.
	loadingSpinnerSize float32 = 28
)

// loadingContent centers a spinner and label: the shared body of the
// first-load panel and the per-pane busy overlay.
func loadingContent(id, label string, th gui.Theme) []gui.View {
	return []gui.View{
		gui.SvgSpinner(gui.SvgSpinnerCfg{
			ID:     id + "-spin",
			Kind:   gui.SvgSpinner90Ring,
			Width:  loadingSpinnerSize,
			Height: loadingSpinnerSize,
		}),
		gui.Text(gui.TextCfg{Text: label, TextStyle: th.TextStyleSecondary, Sizing: gui.FitFit}),
	}
}

// panelLoadingView is the whole-panel spinner shown until the first
// listings land.
func panelLoadingView() gui.View {
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "sftp-panel-loading",
		Sizing:  gui.FillFill,
		VAlign:  gui.VAlignMiddle,
		HAlign:  gui.HAlignCenter,
		Spacing: gui.SpacingSmall,
		Content: loadingContent("sftp-panel-loading", i18n.T("common.loading"), th),
	}))
}

// paneBusyOverlay dims a pane while its listing or an operation is in
// flight and swallows pointer events, so stale rows cannot be acted on
// mid-load.
func paneBusyOverlay(id, label string) gui.View {
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:          id,
		Sizing:      gui.FillFill,
		VAlign:      gui.VAlignMiddle,
		HAlign:      gui.HAlignCenter,
		Spacing:     gui.SpacingSmall,
		Color:       th.ColorPanel.WithOpacity(busyScrimOpacity),
		OnAnyClick:  swallowUnhandled,
		OnMouseDown: swallowUnhandled,
		OnMouseUp:   swallowUnhandled,
		OnMouseMove: swallowUnhandled,
		Content:     loadingContent(id, label, th),
	}))
}

// paneBusyLabel picks the pane's overlay text: an explicit operation
// label wins over the listing one, "" means idle.
func paneBusyLabel(s *app.SFTPState, remote bool) string {
	busy, nav := s.LocalBusy, s.LocalNav
	if remote {
		busy, nav = s.RemoteBusy, s.RemoteNav
	}
	if busy != "" {
		return busy
	}
	if nav != "" {
		return i18n.T("common.loading")
	}
	return ""
}

// paneListLayers stacks a pane's file list under its busy overlay. The
// Stack is unconditional so the list's effective ID, and the scroll
// offset keyed by it, keeps the same ancestry in both states.
func paneListLayers(remote bool, list gui.View, label string) gui.View {
	id := paneID(remote) + "-list"
	layers := []gui.View{list}
	if label != "" {
		layers = append(layers, paneBusyOverlay(id+"-busy", label))
	}
	return gui.Stack(layout.Flush(gui.ContainerCfg{
		ID:      id + "-stack",
		Sizing:  gui.FillFill,
		Content: layers,
	}))
}

// panelKey closes the panel on Escape when no dialog is open.
func panelKey(ctx gui.EventCtx, ctrl *app.Controller, tab *app.Tab) {
	e := ctx.Event
	if e != nil && e.Type == gui.EventKeyDown && e.KeyCode == gui.KeyEscape && !ctx.Window.DialogIsVisible() {
		ctrl.CloseSFTP(ctx.Window, tab.ID)
		ctx.Consume()
		return
	}
	swallowUnhandled(ctx)
}

// panesRow lays out local | transfer column | remote, with a thin
// separator on each side of the transfer column. When the local pane
// is collapsed only the remote pane remains (shell places it beside
// the terminal). Expanding the local pane fades it and the transfer
// column in; the layout switch itself stays instant.
func panesRow(w *gui.Window, ctrl *app.Controller, tab *app.Tab, s *app.SFTPState) gui.View {
	if s.LocalCollapsed {
		return paneView(w, ctrl, tab, s, true)
	}
	th := gui.CurrentTheme()
	alpha := layout.FadeAlpha(w, app.SFTPLocalFadeAnimID(tab.SessID), s.LocalFade)
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "sftp-panes",
		Sizing:  gui.FillFill,
		Spacing: gui.NoSpacing,
		Content: []gui.View{
			layout.Fade(alpha, gui.FillFill, paneView(w, ctrl, tab, s, false)),
			vDivider("sftp-divider-left", th, alpha),
			transferColumn(ctrl, tab, s, alpha),
			vDivider("sftp-divider-right", th, alpha),
			paneView(w, ctrl, tab, s, true),
		},
	}))
}

// vDivider is the 1px separator between a file pane and the transfer
// column. ColorInterior reads clearly against the panel surface,
// unlike the faint default border color. It fades with the local group:
// its width lives on the container, so the fade goes through AmendLayout
// rather than layout.Fade's wrapper.
func vDivider(id string, th gui.Theme, alpha float32) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:          id,
		Sizing:      gui.FixedFill,
		Width:       1,
		Color:       th.ColorInterior,
		AmendLayout: layout.FadeAmend(alpha),
	}))
}
