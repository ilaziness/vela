package shell

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	agentui "github.com/ilaziness/vela/ui/agent"
	"github.com/ilaziness/vela/ui/app"
	chromeui "github.com/ilaziness/vela/ui/chrome"
	dockerui "github.com/ilaziness/vela/ui/docker"
	"github.com/ilaziness/vela/ui/layout"
	"github.com/ilaziness/vela/ui/session"
	sftpui "github.com/ilaziness/vela/ui/sftp"
	transferui "github.com/ilaziness/vela/ui/transfer"
	tunnelui "github.com/ilaziness/vela/ui/tunnel"
)

// Root builds the edge-to-edge shell: icon rail | [bookmarks Sidebar] | main.
func Root(w *gui.Window, ctrl *app.Controller, chrome Chrome) gui.View {
	st := gui.State[app.State](w)
	st.EnsureDefaults(ctrl.NewSSHDraft)
	th := gui.CurrentTheme()

	qcOpen := st.SideVisible && st.ActiveNav == navQuickConnect
	cols := []gui.View{
		IconRail(w, ctrl, chrome),
		vRule(),
		// Always mount so Open animates width instead of mount/unmount.
		// Trailing vRule lives inside the panel so it slides with it
		// instead of hard-cutting when Open flips.
		gui.SidePanel(gui.SidePanelCfg{
			ID:      "quick-connect-sidebar",
			Open:    qcOpen,
			Width:   sidePanelWidth,
			Color:   th.ColorPanel,
			Padding: gui.PaddingNone,
			// Left dock: content pinned to the outer (left) edge.
			Side: gui.PanelSideStart,
			// Same tween as the tool slot so both docks move alike.
			TweenDuration: app.SidebarSlideDuration,
			TweenEasing:   gui.EaseInOutCubic,
			Content:       pinnedPanelContent(sidePanelWidth, SidePanel(w, ctrl), vRule()),
		}),
	}
	cols = append(cols, mainPane(w, ctrl, st))
	if st.Frameless {
		// Bottom-right corner resize for the borderless frame; the
		// float child overlays the layout, so it needs no column.
		cols = append(cols, chromeui.ResizeGrip())
	}

	layers := []gui.View{gui.Row(flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Color:   th.ColorBackground,
		Content: cols,
	}))}
	// A press anywhere outside the tab bar's overflow menu closes it, so the
	// catcher covers the whole window (rail and sidebars included). The menu
	// keeps its own float layer (Z 20) above the catcher, so its items stay
	// clickable. The stack carries no ID on purpose: an ID-bearing wrapper
	// would re-scope every effective ID below it, and it stays mounted either
	// way so nothing remounts.
	if st.TabOverflowOpen && st.TabOverflowAt < len(st.Tabs) {
		layers = append(layers, layout.DismissCatcher("tab-overflow-dismiss", func(gui.EventCtx) {
			st.TabOverflowOpen = false
		}))
	}
	if modal := sftpui.ViewerModal(w, ctrl, st); modal != nil {
		layers = append(layers, modal)
	}
	return gui.Stack(flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Content: layers,
	}))
}

func mainPane(w *gui.Window, ctrl *app.Controller, st *app.State) gui.View {
	th := gui.CurrentTheme()
	tab := st.Active()
	var body gui.View
	switch {
	case tab == nil:
		body = gui.Label(i18n.T("shell.tab.open_hint"), th.TextStyleSecondary)
	case tab.Kind == app.TabSession:
		body = session.TerminalPane(w, ctrl, tab)
	default:
		body = session.FormHost(w, ctrl, tab)
	}

	// [terminal (+ SFTP cover/collapse)] [tool Sidebar?] | [tool rail?]
	// Commands is protocol-agnostic; sftp / perf / tunnel / transfers /
	// docker stay SSH-only. SFTP keeps cover-stage and local-collapsed
	// layouts; other tools share one end-side Sidebar with exclusivity.
	if tab != nil && tab.Kind == app.TabSession && tab.SessID != "" {
		stage := body
		if tab.Protocol == termio.ProtocolSSH && app.SFTPSurfaceActive(st, tab) {
			sftpView := sftpSurface(w, ctrl, st, tab)
			collapsed := false
			if s := st.SFTP[tab.SessID]; s != nil {
				collapsed = s.LocalCollapsed
			}
			if collapsed {
				// The collapsed remote pane keeps the dual-pane remote
				// width, so the space the local pane and transfer
				// column gave up goes to the terminal instead.
				stage = gui.Row(flush(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Content: []gui.View{stage, sftpView},
				}))
			} else {
				stage = gui.Stack(flush(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Content: []gui.View{stage, sftpView},
				}))
			}
		}
		body = gui.Row(flush(gui.ContainerCfg{
			Sizing: gui.FillFill,
			Content: []gui.View{
				stage,
				toolSidebar(w, ctrl, tab),
				vRule(),
				session.TabRail(ctrl, tab),
			},
			// The collapsed SFTP pane sizes itself from the stage, the
			// width the dual-pane layout divides in half. Reading the
			// stage child here keeps the measurement exact and costs no
			// extra wrapper; it must be recorded even while SFTP is
			// closed so the first collapsed frame is already correct.
			AmendLayout: func(ctx gui.EventCtx) {
				if ctx.Layout == nil || len(ctx.Layout.Children) == 0 {
					return
				}
				if sh := ctx.Layout.Children[0].Shape; sh != nil {
					app.NoteSFTPStageWidth(ctx.Window, sh.Width)
				}
			},
		}))
	}

	tabs := session.TabBar(w, ctrl)
	body = tabContentFade(w, st, tab, body)
	// Framed: the agent is a sibling of the whole stage so its header
	// lines up with the tab bar. Frameless: the tab bar is the caption
	// strip and stays full-width; the agent Sidebar only shares the body.
	var pane gui.View
	if st.Frameless {
		pane = gui.Column(flush(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			Color:   th.ColorBackground,
			Content: []gui.View{tabs, agentDock(w, ctrl, st, body)},
		}))
	} else {
		pane = agentDock(w, ctrl, st, gui.Column(flush(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			Color:   th.ColorBackground,
			Content: []gui.View{tabs, body},
		})))
	}
	return pane
}

// tabContentFadeAnimID is the single fade animation of the main pane's
// content. The pane is replaced in place, so one ID is enough and a
// fade still running is restarted rather than stacked.
const tabContentFadeAnimID = "shell-tab-content-fade"

// tabContentFade fades the active tab's content in whenever the region
// starts showing something else, so it never pops in fully drawn. The
// key covers the tab and what it renders: a connect form turning into
// its terminal keeps the same tab, and only the kind changes. Detection
// is state difference, not a click handler, so every switch path (chip,
// close, keyboard, connect) triggers it. The tab bar itself stays
// opaque; only the pane below it fades.
func tabContentFade(w *gui.Window, st *app.State, tab *app.Tab, body gui.View) gui.View {
	layout.FadeOnChange(w, tabContentFadeAnimID, tabContentKey(tab), &st.TabContentKey, &st.TabContentFade)
	return layout.Fade(layout.FadeAlpha(w, tabContentFadeAnimID, st.TabContentFade), gui.FillFill, body)
}

// tabContentKey names what the main pane currently shows: the tab plus
// whether it renders a terminal or its connection form. Pane switches
// inside one tab keep the same key, so they do not replay the fade.
func tabContentKey(tab *app.Tab) string {
	switch {
	case tab == nil:
		return ""
	case tab.Kind == app.TabSession:
		return "session:" + tab.ID
	default:
		return "form:" + tab.ID
	}
}

// sftpSurface wraps the SFTP view with close/open opacity so A→B
// exclusivity is not a hard unmount cut. Cover/collapse layout is
// unchanged; only the mount and the per-shape opacity track Fade.
//
// go-gui opacity is per shape, not inherited by children, so the fade
// is pushed down the generated subtree from AmendLayout (see
// layout.FadeSubtree) — setting it on this wrapper alone paints nothing.
func sftpSurface(w *gui.Window, ctrl *app.Controller, st *app.State, tab *app.Tab) gui.View {
	fade := float32(1)
	collapsed := false
	if s := st.SFTP[tab.SessID]; s != nil {
		collapsed = s.LocalCollapsed
		switch {
		case s.Fade > 0:
			fade = s.Fade
		case !tab.SFTPOpen:
			fade = 0
		case w.HasAnimation(app.SFTPFadeAnimID(tab.SessID)):
			// Fade-in just started from 0: draw the first frame
			// transparent instead of popping in at full opacity.
			fade = 0
		}
	}
	cfg := flush(gui.ContainerCfg{
		ID:          "sftp-surface",
		Sizing:      gui.FillFill,
		Content:     []gui.View{sftpui.View(w, ctrl, tab)},
		AmendLayout: layout.FadeAmend(fade),
	})
	if collapsed {
		// Hold the remote pane at its dual-pane width: the space the
		// local pane and transfer column gave up goes to the terminal,
		// so toggling the local pane never resizes the remote pane.
		pw := app.SFTPCollapsedPanelWidth(st.SFTPStageWidth, sftpui.CollapseOverhead())
		// The recorded stage is one frame behind a window resize, so
		// bound the width by the window: the stage is never wider than
		// the window, and an unclamped stale value would squeeze the
		// terminal to a sliver for that frame. At rest the clamp is
		// inert; it only bounds the lag.
		if winW, _ := w.WindowSize(); winW > 0 {
			if maxW := app.SFTPCollapsedPanelWidth(float32(winW), sftpui.CollapseOverhead()); maxW > 0 && pw > maxW {
				pw = maxW
			}
		}
		if pw > 0 {
			cfg.Sizing = gui.FixedFill
			cfg.Width = pw
		}
	}
	return gui.Column(cfg)
}

// pinnedPanelContent wraps a dock's content at its design width so a
// sliding SidePanel can pin it to the outer edge (Side: PanelSideEnd /
// PanelSideStart) and cut it on the inner one. Without the fixed width
// the content would shrink with the slot, reflow every frame, and Side
// would be inert.
func pinnedPanelContent(width float32, content ...gui.View) []gui.View {
	// A Row, not a Column: the panel and its trailing divider sit side by
	// side. Stacking them vertically made each Fill-height child take half
	// the dock, so the quick-connect tree ended mid-panel with its
	// scrollbar floating in the middle.
	return []gui.View{gui.Row(flush(gui.ContainerCfg{
		Sizing:  gui.FixedFill,
		Width:   width,
		Content: content,
	}))}
}

// toolSidebar is the shared end-side animated slot for commands / perf /
// tunnel / transfer / docker. SFTP is excluded (cover/collapse elsewhere).
func toolSidebar(w *gui.Window, ctrl *app.Controller, tab *app.Tab) gui.View {
	th := gui.CurrentTheme()
	kind := app.ActiveToolSidebar(tab)
	open := kind != app.PanelNone
	show := kind
	if show == app.PanelNone {
		show = tab.LastRightTool
	}
	width := app.RightPanelWidth(show)
	var content []gui.View
	if show != app.PanelNone {
		if v := toolPanelView(w, ctrl, tab, show); v != nil {
			// Keep the panel's design width while the slot slides, so
			// SidePanel's Side=End can pin it to the outer edge and cut
			// it on the inner one.
			content = pinnedPanelContent(width, v)
		}
	}
	return gui.SidePanel(gui.SidePanelCfg{
		ID:      "session-tool-sidebar",
		Open:    open,
		Width:   width,
		Color:   th.ColorPanel,
		Padding: gui.PaddingNone,
		// End dock: content pinned to the outer (right) edge and cut on
		// the inner edge, so the panel slides in from the window edge
		// instead of reading as a wipe.
		Side: gui.PanelSideEnd,
		// One shared slide duration keeps a single toggle and an A→B
		// switch moving at the same speed.
		TweenDuration: app.SidebarSlideDuration,
		TweenEasing:   gui.EaseInOutCubic,
		Content:       content,
	})
}

func toolPanelView(w *gui.Window, ctrl *app.Controller, tab *app.Tab, kind app.PanelKind) gui.View {
	switch kind {
	case app.PanelPerf:
		return session.PerfPanel(w, ctrl, tab)
	case app.PanelTunnel:
		return tunnelui.TunnelPanel(ctrl, tab)
	case app.PanelTransfer:
		return transferui.TransferPanel(ctrl, tab)
	case app.PanelCommands:
		return session.CommandsPanel(ctrl, tab)
	case app.PanelDocker:
		return dockerui.DockerPanel(w, ctrl, tab)
	default:
		return nil
	}
}

// agentDock docks the assistant on the right of first. The divider is a
// real Splitter, so the assistant can be resized by dragging; the same
// splitter also plays the open/close slide by animating its ratio, which
// keeps one widget responsible for both.
//
// The splitter is unconditional: focus, blur tracking and scroll offsets
// are keyed by effective ID, so mounting it only while open re-keyed the
// first pane on every toggle. Closed keeps the tree and collapses the
// second pane.
func agentDock(w *gui.Window, ctrl *app.Controller, st *app.State, first gui.View) gui.View {
	// The panel content follows the tool-sidebar LastRightTool pattern:
	// once shown, keep building it while Open is false so the close
	// slide is not an empty strip.
	var content []gui.View
	if st.AgentOpen || st.AgentKeepContent {
		content = []gui.View{agentui.Panel(w, ctrl)}
	}

	cfg := gui.SplitterCfg{
		ID:          "agent-split",
		Orientation: gui.SplitterHorizontal,
		Sizing:      gui.FillFill,
		First: gui.SplitterPaneCfg{
			Content: []gui.View{first},
			MinSize: 240,
		},
		Second: gui.SplitterPaneCfg{
			Content: content,
		},
	}
	// A minimum width applies only once the dock has settled open. During
	// any slide the pane must be free to reach 0: a minimum would pin the
	// collapse and then jump the rest, and it also stopped the open slide
	// from starting at the collapsed edge.
	if st.AgentOpen && !app.AgentSliding(w) {
		cfg.Second.MinSize = app.AgentMinWidth
	}
	if !st.AgentOpen && !app.AgentClosing(w) {
		// Closed: the second pane sits at zero width and the handle is
		// painted out (a handle cannot go below a pixel). No OnChange
		// either, so a stray press on the invisible line cannot rewrite
		// the stored ratio.
		cfg.Collapsed = gui.SplitterCollapseSecond
		cfg.Second.Collapsible = true
		cfg.HandleSize = gui.SomeF(1)
		cfg.ColorHandle = gui.ColorTransparent
		cfg.ColorGrip = gui.ColorTransparent
		return agentDockStage(gui.Splitter(cfg))
	}
	// Open, or still sliding closed: render the animated ratio so the
	// slide is visible rather than snapping shut.
	cfg.Ratio = gui.SomeF(app.AgentSplitRatio(st))
	cfg.HandleSize = gui.SomeF(4)
	cfg.OnChange = func(r float32, _ gui.SplitterCollapsed, ctx gui.EventCtx) {
		// The dock owns what a drag means; the shell only reports it.
		ctrl.AgentDockDragged(ctx.Window, r)
	}
	return agentDockStage(gui.Splitter(cfg))
}

// agentDockStage reports the dock's laid-out width to the app, which
// needs it to turn the default pixel width into a share. The splitter
// owns its own AmendLayout, so the report rides on a wrapper.
func agentDockStage(inner gui.View) gui.View {
	return gui.Column(flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Content: []gui.View{inner},
		AmendLayout: func(ctx gui.EventCtx) {
			app.AgentNoteStageWidth(ctx.Window, ctx.Layout.Shape.Width)
		},
	}))
}
