package shell_test

import (
	"net"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/svg"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

func TestMCPRailButtonState(t *testing.T) {
	ctrl, svc := newMCPRailController(t)
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  &app.State{},
	})
	w.SetSvgParser(svg.New())
	render := func() *gui.Layout {
		return w.TestRender(func(win *gui.Window) gui.View {
			return shell.Root(win, ctrl, shell.Chrome{})
		})
	}

	root := render()
	mcp, ok := findID(root, "rail-mcp")
	if !ok || mcp.Shape == nil {
		t.Fatal("missing rail-mcp")
	}
	settings, ok := findID(root, "rail-settings")
	if !ok || settings.Shape == nil {
		t.Fatal("missing rail-settings")
	}
	if mcp.Shape.X != settings.Shape.X || mcp.Shape.Y+mcp.Shape.Height > settings.Shape.Y {
		t.Fatalf("rail-mcp (x=%.1f y=%.1f h=%.1f) is not directly above rail-settings (x=%.1f y=%.1f)",
			mcp.Shape.X, mcp.Shape.Y, mcp.Shape.Height, settings.Shape.X, settings.Shape.Y)
	}
	if _, ok := findID(root, "rail-mcp-dot"); ok {
		t.Fatal("stopped MCP server must not show the green dot")
	}

	if err := svc.SetBuiltinMCPServerEnabled(true); err != nil {
		t.Fatal(err)
	}
	root = render()
	dot, ok := findID(root, "rail-mcp-dot")
	if !ok || dot.Shape == nil {
		t.Fatal("running MCP server is missing the green dot")
	}
	if dot.Shape.Width != 6 || dot.Shape.Height != 6 {
		t.Fatalf("dot size = %.1fx%.1f, want 6x6", dot.Shape.Width, dot.Shape.Height)
	}
	if got, want := dot.Shape.Color.Hex(), gui.CurrentTheme().TextStyleSuccess.Color.Hex(); got != want {
		t.Fatalf("dot color = %s, want theme success %s", got, want)
	}
	if dot.Shape.X+dot.Shape.Width > mcp.Shape.X+mcp.Shape.Width ||
		dot.Shape.Y < mcp.Shape.Y {
		t.Fatalf("dot (x=%.1f y=%.1f) escapes the rail button (x=%.1f y=%.1f w=%.1f)",
			dot.Shape.X, dot.Shape.Y, mcp.Shape.X, mcp.Shape.Y, mcp.Shape.Width)
	}
	if dot.Shape.X+dot.Shape.Width/2 <= mcp.Shape.X+mcp.Shape.Width/2 ||
		dot.Shape.Y+dot.Shape.Height/2 >= mcp.Shape.Y+mcp.Shape.Height/2 {
		t.Fatalf("dot center (x=%.1f y=%.1f) is not in the button's top-right quadrant",
			dot.Shape.X+dot.Shape.Width/2, dot.Shape.Y+dot.Shape.Height/2)
	}
	t.Logf("rail-mcp x=%.1f y=%.1f w=%.1f h=%.1f; dot x=%.1f y=%.1f w=%.1f h=%.1f",
		mcp.Shape.X, mcp.Shape.Y, mcp.Shape.Width, mcp.Shape.Height,
		dot.Shape.X, dot.Shape.Y, dot.Shape.Width, dot.Shape.Height)

	if err := svc.SetBuiltinMCPServerEnabled(false); err != nil {
		t.Fatal(err)
	}
	root = render()
	if _, ok := findID(root, "rail-mcp-dot"); ok {
		t.Fatal("stopped MCP server still shows the green dot")
	}
}

func TestMCPRailClickStartsAndStops(t *testing.T) {
	ctrl, svc := newMCPRailController(t)
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  &app.State{},
	})
	w.SetSvgParser(svg.New())
	render := func() *gui.Layout {
		return w.TestRender(func(win *gui.Window) gui.View {
			return shell.Root(win, ctrl, shell.Chrome{})
		})
	}
	click := func() {
		ids := w.ResolveID("rail-mcp-hit")
		if len(ids) == 0 {
			t.Fatal("missing rail-mcp-hit")
		}
		if err := w.TestClick(ids[0]); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(running bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			// TestStep runs FrameFn, which flushes QueueCommand callbacks.
			w.TestStep(0)
			if ctrl.MCPServerRunning() == running && !ctrl.MCPToggleBusy() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for MCP running=%v (got running=%v busy=%v)",
					running, ctrl.MCPServerRunning(), ctrl.MCPToggleBusy())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	render()
	click()
	wait(true)
	if !svc.MCPServerStatus().Running {
		t.Fatal("rail click did not start the MCP server")
	}
	if dot, ok := findID(w.TestRender(nil), "rail-mcp-dot"); !ok || dot.Shape == nil {
		t.Fatal("running MCP server is missing the green dot")
	}

	click()
	wait(false)
	if svc.MCPServerStatus().Running {
		t.Fatal("second rail click did not stop the MCP server")
	}
	if _, ok := findID(w.TestRender(nil), "rail-mcp-dot"); ok {
		t.Fatal("stopped MCP server still shows the green dot")
	}
}

func TestMCPRailClickStartFailureKeepsIconNormal(t *testing.T) {
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	port := blocker.Addr().(*net.TCPAddr).Port

	store := &config.Store{Config: &config.Config{
		AI: ai.Config{MCPServer: ai.MCPServerConfig{Port: port}},
	}}
	svc := agent.New(agent.Deps{Store: store, Logger: zap.NewNop()})
	t.Cleanup(svc.ShutdownMCP)
	ctrl := app.NewController(nil, nil, zap.NewNop())
	ctrl.SetAgent(svc)

	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  &app.State{},
	})
	w.SetSvgParser(svg.New())
	render := func() *gui.Layout {
		return w.TestRender(func(win *gui.Window) gui.View {
			return shell.Root(win, ctrl, shell.Chrome{})
		})
	}
	render()
	ids := w.ResolveID("rail-mcp-hit")
	if len(ids) == 0 {
		t.Fatal("missing rail-mcp-hit")
	}
	if err := w.TestClick(ids[0]); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		// TestStep runs FrameFn, which flushes QueueCommand callbacks.
		w.TestStep(0)
		if !ctrl.MCPToggleBusy() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("rail click on an occupied port never settled")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if svc.MCPServerStatus().Running {
		t.Fatal("failed start must not mark the MCP server running")
	}
	if svc.MCPServerStatus().Err == "" {
		t.Fatal("failed start should record the listen error")
	}
	if store.Config.AI.MCPServer.Enabled {
		t.Fatal("failed start must not persist Enabled=true")
	}
	if _, ok := findID(w.TestRender(nil), "rail-mcp-dot"); ok {
		t.Fatal("failed start must leave the normal MCP icon without the green dot")
	}
}

func newMCPRailController(t *testing.T) (*app.Controller, *agent.Service) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	store := &config.Store{Config: &config.Config{
		AI: ai.Config{MCPServer: ai.MCPServerConfig{Port: port}},
	}}
	svc := agent.New(agent.Deps{Store: store, Logger: zap.NewNop()})
	t.Cleanup(svc.ShutdownMCP)
	ctrl := app.NewController(nil, nil, zap.NewNop())
	ctrl.SetAgent(svc)
	return ctrl, svc
}
