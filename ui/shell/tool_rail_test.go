package shell_test

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/svg"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

// TestConnectedSessionShowsToolRail asserts the right tool rail appears
// for any connected protocol, and the commands panel nests at 360px.
func TestConnectedSessionShowsToolRail(t *testing.T) {
	i18n.SetLanguage("en")
	for _, proto := range []termio.Protocol{termio.ProtocolSSH, termio.ProtocolSerial} {
		st := &app.State{
			ActiveTab: "t1",
			Tabs: []app.Tab{{
				ID: "t1", Kind: app.TabSession, Title: "sess",
				SessID: "s1", Status: app.TabStatusConnected, Protocol: proto,
				CommandsOpen: true,
				Panes: []app.Pane{{
					SessID: "s1", Status: app.TabStatusConnected, Protocol: proto,
				}},
			}},
		}
		w := gui.NewTestWindow(t, gui.WindowCfg{
			Width:  1100,
			Height: 700,
			State:  st,
		})
		w.SetSvgParser(svg.New())
		root := w.TestRender(func(win *gui.Window) gui.View {
			return shell.Root(win, &app.Controller{}, shell.Chrome{})
		})

		rail, ok := findID(root, "tool-rail")
		if !ok || rail.Shape == nil {
			t.Fatalf("%s: missing tool-rail", proto)
		}
		if rail.Shape.Width != 30 {
			t.Fatalf("%s: rail width = %v, want 30", proto, rail.Shape.Width)
		}
		if _, ok := findID(root, "tool-commands"); !ok {
			t.Fatalf("%s: missing tool-commands", proto)
		}
		panel, ok := findID(root, "commands-panel-t1")
		if !ok || panel.Shape == nil {
			t.Fatalf("%s: missing commands-panel-t1", proto)
		}
		sb, ok := findID(root, "session-tool-sidebar")
		if !ok || sb.Shape == nil {
			t.Fatalf("%s: missing session-tool-sidebar", proto)
		}
		// Panel Fills the Sidebar content box (Sidebar chrome/border can
		// eat ~2px; Sidebar owns the 360 design width).
		const fillEps float32 = 2
		if absDiff(panel.Shape.Width, sb.Shape.Width) > fillEps {
			t.Fatalf("%s: panel width = %v, sidebar = %v (want Fill)", proto,
				panel.Shape.Width, sb.Shape.Width)
		}
		if absDiff(sb.Shape.Width, 360) > geomEps {
			t.Fatalf("%s: sidebar width = %v, want 360", proto, sb.Shape.Width)
		}
		if proto == termio.ProtocolSerial {
			if _, ok := findID(root, "tool-perf"); ok {
				t.Fatal("serial session should not show tool-perf")
			}
		}
	}
}
