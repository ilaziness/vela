package shell_test

import (
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

// toolSidebarState is a connected SSH tab with commands showing.
func toolSidebarState() *app.State {
	return &app.State{
		ActiveTab: "t1",
		Tabs: []app.Tab{{
			ID: "t1", Kind: app.TabSession, Title: "sess",
			SessID: "s1", Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			CommandsOpen:  true,
			LastRightTool: app.PanelCommands,
			Panes: []app.Pane{{
				SessID: "s1", Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			}},
		}},
	}
}

// TestToolSidebarSwitchAnimates is the A→B regression: switching from
// commands to tunnel must collapse the Sidebar (width shrinking, old
// panel still mounted) before the incoming panel expands. The old
// behaviour swapped content in place with no motion at all.
func TestToolSidebarSwitchAnimates(t *testing.T) {
	i18n.SetLanguage("en")
	st := toolSidebarState()
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1100, Height: 700, State: st})
	render := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	open := w.TestRender(render)
	sb := mustShape(t, w, open, "session-tool-sidebar")
	if absDiff(sb.Width, 360) > geomEps {
		t.Fatalf("commands sidebar width=%.1f want 360", sb.Width)
	}

	// A→B: the outgoing panel closes and nothing opens yet.
	ctrl := &app.Controller{}
	ctrl.TogglePanel(w, "t1", app.PanelTunnel)
	if st.Tabs[0].TunnelOpen || st.Tabs[0].CommandsOpen {
		t.Fatal("switch should close the outgoing panel before opening the next")
	}
	w.TestStep(0)
	_ = w.TestRender(nil)
	w.TestStep(60 * time.Millisecond)
	mid := w.TestRender(nil)
	midSb := mustShape(t, w, mid, "session-tool-sidebar")
	if midSb.Width >= 360-geomEps || midSb.Width <= geomEps {
		t.Fatalf("mid-switch sidebar width=%.1f want between 0 and 360", midSb.Width)
	}

	// The pending panel opens after the switch delay and expands back.
	for i := 0; i < 8; i++ {
		w.TestStep(100 * time.Millisecond)
		_ = w.TestRender(nil)
	}
	done := w.TestRender(nil)
	if _, ok := findID(done, "tunnel-panel-t1"); !ok {
		t.Fatal("tunnel panel missing after the switch settled")
	}
	sb = mustShape(t, w, done, "session-tool-sidebar")
	if absDiff(sb.Width, 360) > geomEps {
		t.Fatalf("settled sidebar width=%.1f want 360", sb.Width)
	}
}

// TestSFTPFadeAppliesToSubtree guards that the surface fade reaches the
// shapes that actually paint. go-gui opacity is per shape, so a fade set
// on the wrapper alone left the panel fully opaque.
func TestSFTPFadeAppliesToSubtree(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{
		ActiveTab: "t1",
		Tabs: []app.Tab{{
			ID: "t1", Kind: app.TabSession, SessID: "s1",
			Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			SFTPOpen: true,
			Panes: []app.Pane{{
				SessID: "s1", Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			}},
		}},
		SFTP: map[string]*app.SFTPState{
			"s1": {Status: app.SFTPReady, RemoteDir: "/srv", Fade: 0.5},
		},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1200, Height: 800, State: st})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})

	surface, ok := findID(root, "sftp-surface")
	if !ok || surface.Shape == nil {
		t.Fatal("missing sftp-surface")
	}
	panel, pok := findID(root, app.SFTPPanelID)
	if !pok || panel.Shape == nil {
		t.Fatal("missing sftp panel")
	}
	if panel.Shape.Opacity > 0.6 {
		t.Fatalf("faded sftp panel opacity=%.2f want ~0.5 (fade must reach children)",
			panel.Shape.Opacity)
	}
}
