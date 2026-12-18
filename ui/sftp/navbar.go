package sftpui

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	navBarHeight   float32 = 30
	paneHeadHeight float32 = 24
	rowHeight      float32 = 24
	toolBtn        float32 = 24
)

// paneView builds one file pane (local or remote).
func paneView(w *gui.Window, ctrl *app.Controller, tab *app.Tab, s *app.SFTPState, remote bool) gui.View {
	th := gui.CurrentTheme()
	sessID := tab.SessID

	var list gui.View
	var head gui.View
	var nav gui.View
	var onDrop func(gui.EventCtx)
	if remote {
		onDrop = func(ctx gui.EventCtx) {
			ctx.Consume()
			if p := ctx.Event.FilePath; p != "" {
				ctrl.SFTPUploadLocalPaths(ctx.Window, sessID, []string{p})
			}
		}
		nav = remoteNavBar(ctrl, sessID, s)
		head = fileHeader(true)
		list = remoteFileList(w, ctrl, tab, s)
	} else {
		nav = localNavBar(ctrl, sessID, s)
		head = fileHeader(false)
		list = localFileList(w, ctrl, tab, s)
	}

	list = paneListLayers(remote, list, paneBusyLabel(s, remote))
	content := []gui.View{nav, head, list}
	// Dual-pane mode needs an equalizing floor so local/remote stay
	// lockstep. Collapsed mode sits beside the terminal: a huge floor
	// would starve the left half, so skip it there.
	if !s.LocalCollapsed {
		content = append(content, widthFloor(w))
	}

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:         paneID(remote),
		Sizing:     gui.FillFill,
		Color:      th.ColorPanel,
		Spacing:    gui.NoSpacing,
		OnFileDrop: onDrop,
		Content:    content,
	}))
}

// widthFloor pins the pane's measured width to a value far wider than
// any content. go-gui's Fill sizing starts from each child's measured
// (content) width and only water-fills the remainder, so two panes
// with different content widths drift apart once space runs short.
// Equal measured widths keep the two Fill panes in lockstep at every
// window size. The sizer is zero-height and invisible; its Width seeds
// Shape.Width while leaving MinWidth at ~0, so it never constrains
// the arranged size.
func widthFloor(w *gui.Window) gui.View {
	winW, _ := w.WindowSize()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing: gui.FitFit,
		Width:  float32(winW) + 2048,
		Height: 0,
	}))
}

func paneID(remote bool) string {
	if remote {
		return "sftp-pane-remote"
	}
	return "sftp-pane-local"
}

// remoteNavBar is the remote pane's path/navigation row.
func remoteNavBar(ctrl *app.Controller, sessID string, s *app.SFTPState) gui.View {
	th := gui.CurrentTheme()
	atRoot := s.RemoteDir == "/" || s.RemoteDir == ""
	collapseTip := i18n.T("sftp.collapse_local")
	if s.LocalCollapsed {
		collapseTip = i18n.T("sftp.expand_local")
	}
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFixed,
		Height:  navBarHeight,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(0, 4, 0, 4),
		Content: []gui.View{
			iconBtn("sftp-toggle-local", gui.IconColumns, collapseTip, th, s.LocalCollapsed, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPToggleLocalPane(ctx.Window, sessID)
			}),
			iconBtn("sftp-remote-up", gui.IconArrowUp, i18n.T("sftp.go_up"), th, atRoot, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPGoUpRemote(ctx.Window, sessID)
			}),
			gui.Input(gui.InputCfg{
				ID:          "sftp-remote-path",
				Text:        s.RemoteInput,
				Placeholder: "/",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, ctx gui.EventCtx) {
					s.RemoteInput = v
				},
				// Enter fires both OnTextCommit(Enter) and OnEnter;
				// handling the commit reason once avoids a double
				// navigation. Blur commits are ignored.
				OnTextCommit: func(v string, reason gui.InputCommitReason, ctx gui.EventCtx) {
					if reason == gui.InputCommitEnter {
						ctrl.SFTPGoToRemote(ctx.Window, sessID, v)
					}
				},
			}),
			iconBtn("sftp-remote-go", gui.IconArrowRight, i18n.T("sftp.navigate_to_path"), th, false, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPGoToRemote(ctx.Window, sessID, s.RemoteInput)
			}),
			iconBtn("sftp-remote-refresh", gui.IconSync, i18n.T("common.refresh"), th, false, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPRefreshRemote(ctx.Window, sessID)
			}),
			iconBtn("sftp-remote-hidden", gui.IconEye, hiddenTip(s.RemoteShowHidden), th, s.RemoteShowHidden, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPToggleHiddenRemote(ctx.Window, sessID)
			}),
		},
	}))
}

// localNavBar is the local pane's path/navigation row.
func localNavBar(ctrl *app.Controller, sessID string, s *app.SFTPState) gui.View {
	th := gui.CurrentTheme()
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFixed,
		Height:  navBarHeight,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(0, 4, 0, 4),
		Content: []gui.View{
			iconBtn("sftp-local-up", gui.IconArrowUp, i18n.T("sftp.go_up"), th, s.LocalAtRoot, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPGoUpLocal(ctx.Window, sessID)
			}),
			gui.Input(gui.InputCfg{
				ID:          "sftp-local-path",
				Text:        s.LocalInput,
				Placeholder: "~/",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, ctx gui.EventCtx) {
					s.LocalInput = v
				},
				OnTextCommit: func(v string, reason gui.InputCommitReason, ctx gui.EventCtx) {
					if reason == gui.InputCommitEnter {
						ctrl.SFTPGoToLocal(ctx.Window, sessID, v)
					}
				},
			}),
			iconBtn("sftp-local-go", gui.IconArrowRight, i18n.T("sftp.navigate_to_path"), th, false, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPGoToLocal(ctx.Window, sessID, s.LocalInput)
			}),
			iconBtn("sftp-local-refresh", gui.IconSync, i18n.T("common.refresh"), th, false, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPRefreshLocal(ctx.Window, sessID)
			}),
			iconBtn("sftp-local-hidden", gui.IconEye, hiddenTip(s.LocalShowHidden), th, s.LocalShowHidden, func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPToggleHiddenLocal(ctx.Window, sessID)
			}),
		},
	}))
}

// hiddenTip picks the dotfile toggle tooltip.
func hiddenTip(show bool) string {
	if show {
		return i18n.T("sftp.hide_dotfiles")
	}
	return i18n.T("sftp.show_dotfiles")
}

// iconBtn is a small square icon button with a hover tip.
func iconBtn(id, glyph, tip string, th gui.Theme, active bool, onClick func(gui.EventCtx)) gui.View {
	return tipBtn(id, glyph, tip, th, toolBtn, gui.ButtonGhost, active, false, onClick)
}

// tipBtn is a fixed-size icon button with a hover tip; the shared
// layout.IconTipButton does the Interactive+Button+Tooltip wiring.
// Buttons larger than 26px take the medium icon, matching the old rule.
func tipBtn(id, glyph, tip string, th gui.Theme, size float32, variant gui.ButtonVariant, active, disabled bool, onClick func(gui.EventCtx)) gui.View {
	icon := th.TextStyleIconSmall
	if size > 26 {
		icon = th.TextStyleIconMedium
	}
	return layout.IconTipButton(layout.IconTipButtonCfg{
		ID:        "tipbtn-" + id,
		Glyph:     glyph,
		Tip:       tip,
		Th:        th,
		OnClick:   onClick,
		Variant:   variant,
		Active:    active,
		Disabled:  disabled,
		Size:      size,
		Icon:      icon,
		Padding:   gui.PaddingNone,
		Radius:    gui.RadiusSmall,
		Placement: layout.TipBelow,
	})
}
