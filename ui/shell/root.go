package shell

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	agentui "github.com/ilaziness/vela/ui/agent"
	"github.com/ilaziness/vela/ui/app"
	chromeui "github.com/ilaziness/vela/ui/chrome"
	dockerui "github.com/ilaziness/vela/ui/docker"
	"github.com/ilaziness/vela/ui/session"
	sftpui "github.com/ilaziness/vela/ui/sftp"
	transferui "github.com/ilaziness/vela/ui/transfer"
	tunnelui "github.com/ilaziness/vela/ui/tunnel"
)

// Root builds the edge-to-edge shell: icon rail | [bookmarks] | main.
func Root(w *gui.Window, ctrl *app.Controller, chrome Chrome) gui.View {
	st := gui.State[app.State](w)
	st.EnsureDefaults(ctrl.NewSSHDraft)
	th := gui.CurrentTheme()

	cols := []gui.View{IconRail(w, ctrl, chrome), vRule()}
	if st.SideVisible && st.ActiveNav == navQuickConnect {
		cols = append(cols, SidePanel(w, ctrl), vRule())
	}
	cols = append(cols, mainPane(w, ctrl, st))
	if st.Frameless {
		// Bottom-right corner resize for the borderless frame; the
		// float child overlays the layout, so it needs no column.
		cols = append(cols, chromeui.ResizeGrip())
	}

	return gui.Row(flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Color:   th.ColorBackground,
		Content: cols,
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

	// [terminal] [side panel?] | [tool rail?] — the rail belongs to any
	// live connected session. Commands is protocol-agnostic; sftp /
	// perf / tunnel / transfers stay SSH-only. Dual-pane SFTP stacks
	// over the stage; a collapsed local pane sits beside the terminal.
	// The rail and tab bar stay visible and the terminal keeps running.
	if tab != nil && tab.Kind == app.TabSession && tab.SessID != "" {
		stage := body
		if tab.Protocol == termio.ProtocolSSH {
			if tab.PerfOpen {
				stage = gui.Row(flush(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Content: []gui.View{stage, session.PerfPanel(w, ctrl, tab)},
				}))
			}
			if tab.TunnelOpen {
				stage = gui.Row(flush(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Content: []gui.View{stage, tunnelui.TunnelPanel(ctrl, tab)},
				}))
			}
			if tab.TransferOpen {
				stage = gui.Row(flush(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Content: []gui.View{stage, transferui.TransferPanel(ctrl, tab)},
				}))
			}
			if tab.DockerOpen {
				stage = gui.Row(flush(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Content: []gui.View{stage, dockerui.DockerPanel(w, ctrl, tab)},
				}))
			}
			if tab.SFTPOpen {
				sftpView := sftpui.View(w, ctrl, tab)
				if app.SFTPCoversStage(st, tab) {
					stage = gui.Stack(flush(gui.ContainerCfg{
						Sizing:  gui.FillFill,
						Content: []gui.View{stage, sftpView},
					}))
				} else {
					stage = gui.Row(flush(gui.ContainerCfg{
						Sizing:  gui.FillFill,
						Content: []gui.View{stage, sftpView},
					}))
				}
			}
		}
		if tab.CommandsOpen {
			stage = gui.Row(flush(gui.ContainerCfg{
				Sizing:  gui.FillFill,
				Content: []gui.View{stage, session.CommandsPanel(ctrl, tab)},
			}))
		}
		body = gui.Row(flush(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			Content: []gui.View{stage, vRule(), session.TabRail(ctrl, tab)},
		}))
	}

	tabs := session.TabBar(w, ctrl)
	// Framed: the agent is a sibling of the whole stage so its header
	// lines up with the tab bar. Frameless: the tab bar is the caption
	// strip and stays full-width; the splitter only shares the body
	// (terminal / form / tool rails) with the agent.
	if st.Frameless {
		return gui.Column(flush(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			Color:   th.ColorBackground,
			Content: []gui.View{tabs, agentSplit(w, ctrl, st, body)},
		}))
	}
	return agentSplit(w, ctrl, st, gui.Column(flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Color:   th.ColorBackground,
		Content: []gui.View{tabs, body},
	})))
}

// agentSplit docks the assistant on the right of first. Ratio is the
// first-pane share, clamped so the agent never exceeds 60% of the split.
// The splitter is unconditional: focus, blur tracking and scroll offsets
// are keyed by effective ID, so adding it only while open re-keyed the
// first pane on every toggle. Closed keeps the tree and collapses the
// second pane.
func agentSplit(w *gui.Window, ctrl *app.Controller, st *app.State, first gui.View) gui.View {
	ratio := st.AgentRatio
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.65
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
			MinSize: 280,
		},
	}
	if st.AgentOpen {
		cfg.Ratio = gui.SomeF(ratio)
		cfg.Second.Content = []gui.View{agentui.Panel(w, ctrl)}
		cfg.HandleSize = gui.SomeF(4)
		cfg.OnChange = func(r float32, _ gui.SplitterCollapsed, ctx gui.EventCtx) {
			r = f32Clamp01(r)
			if r < 0.4 {
				r = 0.4
			}
			if r > 0.95 {
				r = 0.95
			}
			gui.State[app.State](ctx.Window).AgentRatio = r
		}
		return gui.Splitter(cfg)
	}
	// Closed: an empty second pane pinned to zero. Collapsible is what lets
	// the splitter honour the collapse; the handle cannot go below a pixel, so
	// it is painted out rather than left as a line at the window edge, and with
	// no divider to drag it takes no OnChange — a stray press there must not
	// rewrite the stored ratio.
	cfg.Collapsed = gui.SplitterCollapseSecond
	cfg.Second.Collapsible = true
	cfg.HandleSize = gui.SomeF(1)
	cfg.ColorHandle = gui.ColorTransparent
	cfg.ColorGrip = gui.ColorTransparent
	return gui.Splitter(cfg)
}

func f32Clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
