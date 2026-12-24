package sftpui

import (
	"github.com/go-gui-org/go-edit/edit"
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	viewerModalWidthRatio  float32 = 0.85
	viewerModalHeightRatio float32 = 0.95
	viewerHeaderH          float32 = 42
	viewerScrimAlpha       float32 = 0.55
	viewerCloseBtnSz       float32 = 28
	viewerEditorFontSize   float32 = 15
)

func viewerFilenameStyle(th gui.Theme) gui.TextStyle {
	return th.TextStyleBody.Bold()
}

func viewerEditorFont(th gui.Theme) gui.TextStyle {
	font := th.TextStyleCodeSmall
	font.Size = viewerEditorFontSize
	return font
}

// ViewerModal renders the window-wide read-only file viewer over the app.
// It returns nil when no file is open in the viewer.
func ViewerModal(w *gui.Window, ctrl *app.Controller, st *app.State) gui.View {
	if w == nil || st == nil || st.SFTPViewer == nil {
		return nil
	}
	v := st.SFTPViewer
	th := gui.CurrentTheme()
	winW, winH := w.WindowSize()
	modalW := float32(winW) * viewerModalWidthRatio
	modalH := float32(winH) * viewerModalHeightRatio
	sessID := v.SessionID
	closeViewer := func(ctx gui.EventCtx) {
		ctx.Consume()
		ctrl.SFTPCloseViewer(ctx.Window, sessID)
	}

	header := gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "sftp-viewer-head",
		Sizing:  gui.FillFixed,
		Height:  viewerHeaderH,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingSmall,
		Padding: gui.NewPadding(0, 12, 0, 12),
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				ID:        "sftp-viewer-name",
				Text:      v.Name,
				TextStyle: viewerFilenameStyle(th),
				Sizing:    gui.FillFit,
				Clip:      true,
			}),
			gui.Text(gui.TextCfg{
				ID:        "sftp-viewer-path",
				Text:      v.Path,
				TextStyle: th.TextStyleSecondary,
				Sizing:    gui.FillFit,
				Clip:      true,
			}),
			gui.Text(gui.TextCfg{
				ID:        "sftp-viewer-readonly",
				Text:      i18n.T("sftp.view_readonly"),
				TextStyle: th.TextStyleSecondary,
				Sizing:    gui.FitFit,
			}),
			tipBtn("sftp-viewer-close", gui.IconClose, i18n.T("common.close"), th,
				viewerCloseBtnSz, gui.ButtonGhost, false, false, closeViewer),
		},
	}))

	var body gui.View
	switch {
	case v.Loading:
		body = gui.Column(layout.Flush(gui.ContainerCfg{
			ID:      "sftp-viewer-loading",
			Sizing:  gui.FillFill,
			VAlign:  gui.VAlignMiddle,
			HAlign:  gui.HAlignCenter,
			Spacing: gui.SpacingSmall,
			Content: loadingContent("sftp-viewer-loading", i18n.T("common.loading"), th),
		}))
	case v.Buffer != nil:
		body = edit.Editor(edit.EditorCfg{
			ID:               v.EditorID,
			Buffer:           v.Buffer,
			Decorations:      v.Decorations,
			ShowLineNumbers:  true,
			ShowBracketMatch: true,
			ReadOnly:         true,
			LineWrap:         false,
			Font:             gui.Some(viewerEditorFont(th)),
			Sizing:           gui.FillFill,
			Keymaps: []*edit.Keymap{{
				Name: "sftp-viewer",
				// Escape binds to an unregistered action, so go-edit leaves
				// it unhandled for HandleViewerEvent instead of running
				// cursor.escape.
				Bindings: []edit.Binding{{
					Key:      gui.KeyEscape,
					ActionID: "sftp-viewer.close",
				}},
			}},
		})
	default:
		body = gui.Column(layout.Flush(gui.ContainerCfg{
			Sizing: gui.FillFill,
		}))
	}

	modal := gui.Column(layout.Flush(gui.ContainerCfg{
		ID:           "sftp-viewer",
		Focusable:    true,
		Sizing:       gui.FixedFixed,
		Width:        modalW,
		Height:       modalH,
		Color:        th.ColorPanel,
		ColorBorder:  th.ColorBorder,
		SizeBorder:   gui.BorderPx(1),
		Radius:       gui.RadiusPx(gui.DefaultDialogStyle.Radius),
		Shadow:       gui.DefaultDialogStyle.Shadow,
		Clip:         true,
		ClipContents: true,
		Spacing:      gui.NoSpacing,
		OnKeyDown: func(ctx gui.EventCtx) {
			ev := ctx.Event
			if ev != nil && ev.Type == gui.EventKeyDown && ev.KeyCode == gui.KeyEscape {
				return // leave Escape to HandleViewerEvent
			}
			if !ctx.Handled() {
				ctx.Consume()
			}
		},
		Content: []gui.View{header, body},
	}))

	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:        gui.FillFill,
		VAlign:        gui.VAlignMiddle,
		HAlign:        gui.HAlignCenter,
		Color:         th.ColorBackground.WithOpacity(viewerScrimAlpha),
		OnAnyClick:    swallowUnhandled,
		OnMouseDown:   swallowUnhandled,
		OnMouseUp:     swallowUnhandled,
		OnMouseMove:   swallowUnhandled,
		OnMouseScroll: swallowUnhandled,
		// layoutHoverDepth walks siblings without stopping at opaque
		// layers; a no-op hover handler makes the scrim consume hover so
		// HoverStyle on widgets underneath is not painted.
		OnHover: func(gui.EventCtx) {},
		Content: []gui.View{modal},
	}))
}
