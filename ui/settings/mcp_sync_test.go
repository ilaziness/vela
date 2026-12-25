package settings

import (
	"net"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
)

func TestSyncMCPRuntimeMirrorsStateWithoutClobberingDraft(t *testing.T) {
	port := freeMCPTestPort(t)
	store := &config.Store{Config: &config.Config{
		AI: ai.Config{MCPServer: ai.MCPServerConfig{
			Enabled:       true,
			Port:          port,
			AccessKeyHash: "saved-hash",
		}},
	}}
	svc := agent.New(agent.Deps{Store: store, Logger: zap.NewNop()})
	t.Cleanup(svc.ShutdownMCP)
	if err := svc.SetBuiltinMCPServerEnabled(true); err != nil {
		t.Fatal(err)
	}

	st := &State{
		loaded: true,
		AI: ai.Config{MCPServer: ai.MCPServerConfig{
			Enabled:       true,
			Port:          59999,
			AccessKey:     "draft-secret",
			AccessKeyHash: "saved-hash",
		}},
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  900,
		Height: 700,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				return gui.Label("settings", gui.CurrentTheme().TextStyleBody)
			})
		},
	})
	deps := &Deps{Store: store, Agent: svc}
	win.TestRender(nil)

	if err := svc.SetBuiltinMCPServerEnabled(false); err != nil {
		t.Fatal(err)
	}
	syncMCPRuntime(win, deps)
	if st.AI.MCPServer.Enabled {
		t.Fatal("rail stop should mirror Enabled=false into the settings switch")
	}
	if st.MCPStatus.Running {
		t.Fatalf("rail stop should mirror the stopped runtime status, got %+v", st.MCPStatus)
	}
	if st.AI.MCPServer.Port != 59999 || st.AI.MCPServer.AccessKey != "draft-secret" {
		t.Fatalf("sync must keep unsaved port/key drafts, got port=%d key=%q",
			st.AI.MCPServer.Port, st.AI.MCPServer.AccessKey)
	}

	if err := svc.SetBuiltinMCPServerEnabled(true); err != nil {
		t.Fatal(err)
	}
	syncMCPRuntime(win, deps)
	if !st.AI.MCPServer.Enabled {
		t.Fatal("rail start should mirror Enabled=true into the settings switch")
	}
	if !st.MCPStatus.Running {
		t.Fatalf("rail start should mirror the running runtime status, got %+v", st.MCPStatus)
	}
	if st.AI.MCPServer.Port != 59999 || st.AI.MCPServer.AccessKey != "draft-secret" {
		t.Fatalf("sync must keep unsaved port/key drafts, got port=%d key=%q",
			st.AI.MCPServer.Port, st.AI.MCPServer.AccessKey)
	}
}

func freeMCPTestPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}
