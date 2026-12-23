package session

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/svg"

	"github.com/ilaziness/vela/internal/command"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

func TestCommandsTreeNodes(t *testing.T) {
	all := map[string][]command.Info{
		"Beta": {
			{Name: "z", Command: "z", IsCustom: false},
			{Name: "a", Command: "a", IsCustom: true},
		},
		"Alpha": {
			{Name: "one", Command: "echo 1"},
		},
	}
	nodes := commandsTreeNodes(all)
	if len(nodes) != 2 {
		t.Fatalf("cats = %d, want 2", len(nodes))
	}
	if nodes[0].Text != "Alpha" || nodes[1].Text != "Beta" {
		t.Fatalf("cat order = %q, %q", nodes[0].Text, nodes[1].Text)
	}
	kids := nodes[1].Nodes
	if len(kids) != 2 || kids[0].Text != "a *" || kids[1].Text != "z" {
		t.Fatalf("beta kids = %+v", kids)
	}
	if kids[0].Icon != gui.IconPencil || kids[1].Icon != gui.IconTerminal {
		t.Fatalf("icons = %q, %q", kids[0].Icon, kids[1].Icon)
	}
	// The source slice must stay unsorted: the panel reads a shared
	// controller snapshot, not a private copy.
	if all["Beta"][0].Name != "z" {
		t.Fatalf("source mutated: %+v", all["Beta"])
	}
}

func TestLookupCommand(t *testing.T) {
	all := map[string][]command.Info{
		"Sys": {{Name: "uptime", Command: "uptime -p"}},
	}
	id := cmdNodeCmdPrefix + "Sys" + cmdNodeCmdSep + "uptime"
	if got := lookupCommand(all, id); got != "uptime -p" {
		t.Fatalf("lookup = %q", got)
	}
	if got := lookupCommand(all, cmdNodeCatPrefix+"Sys"); got != "" {
		t.Fatalf("category lookup = %q, want empty", got)
	}
	if got := lookupCommand(nil, id); got != "" {
		t.Fatalf("nil map lookup = %q", got)
	}
}

func TestCommandsPanelGeometry(t *testing.T) {
	i18n.SetLanguage("en")
	tab := &app.Tab{
		ID: "t1", Kind: app.TabSession, SessID: "s1",
		Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
		CommandsOpen: true,
	}
	ctrl := &app.Controller{}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 900, Height: 600})
	w.SetSvgParser(svg.New())
	root := w.TestRender(func(win *gui.Window) gui.View {
		return gui.Row(gui.ContainerCfg{
			Sizing: gui.FillFill,
			Content: []gui.View{
				gui.Label("term", gui.CurrentTheme().TextStyleBody),
				// Sidebar owns width in production; host Fixed here so
				// standalone geometry still asserts the design width.
				gui.Column(layout.Flush(gui.ContainerCfg{
					Sizing:  gui.FixedFill,
					Width:   commandsPanelWidth,
					Content: []gui.View{CommandsPanel(ctrl, tab)},
				})),
				TabRail(ctrl, tab),
			},
		})
	})

	panel, ok := findLayoutID(root, "commands-panel-t1")
	if !ok || panel.Shape == nil {
		t.Fatal("missing commands-panel-t1")
	}
	if panel.Shape.Width != commandsPanelWidth {
		t.Fatalf("panel width = %v, want %v", panel.Shape.Width, commandsPanelWidth)
	}

	rail, ok := findLayoutID(root, "tool-rail")
	if !ok || rail.Shape == nil {
		t.Fatal("missing tool-rail")
	}
	if rail.Shape.Width != toolRailWidth {
		t.Fatalf("rail width = %v, want %v", rail.Shape.Width, toolRailWidth)
	}
	for _, id := range []string{"tool-commands", "tool-sftp", "tool-perf", "tool-tunnel", "tool-transfer", "tool-docker"} {
		if _, ok := findLayoutID(root, id); !ok {
			t.Fatalf("missing %s on SSH rail", id)
		}
	}
}

func TestTabRailSerialShowsCommandsOnly(t *testing.T) {
	i18n.SetLanguage("en")
	tab := &app.Tab{
		ID: "t1", Kind: app.TabSession, SessID: "s1",
		Status: app.TabStatusConnected, Protocol: termio.ProtocolSerial,
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 400})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return TabRail(&app.Controller{}, tab)
	})
	if _, ok := findLayoutID(root, "tool-commands"); !ok {
		t.Fatal("serial rail missing tool-commands")
	}
	for _, id := range []string{"tool-sftp", "tool-perf", "tool-tunnel", "tool-transfer", "tool-docker"} {
		if _, ok := findLayoutID(root, id); ok {
			t.Fatalf("serial rail unexpectedly has %s", id)
		}
	}
}

func findLayoutID(ly *gui.Layout, id string) (*gui.Layout, bool) {
	if ly == nil || ly.Shape == nil {
		return nil, false
	}
	if ly.Shape.ID == id {
		return ly, true
	}
	for i := range ly.Children {
		if found, ok := findLayoutID(&ly.Children[i], id); ok {
			return found, true
		}
	}
	return nil, false
}
