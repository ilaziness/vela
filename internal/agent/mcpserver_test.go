package agent

import (
	"net"
	"strconv"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
)

func TestSetBuiltinMCPServerEnabledPersistsAndToggles(t *testing.T) {
	port := freeLoopbackPort(t)
	store := &config.Store{Config: &config.Config{
		AI: ai.Config{MCPServer: ai.MCPServerConfig{Port: port}},
	}}
	svc := New(Deps{Store: store, Logger: zap.NewNop()})
	t.Cleanup(svc.ShutdownMCP)

	changes := 0
	unsubscribe := svc.AddMCPChangeListener(func() { changes++ })
	defer unsubscribe()

	if err := svc.SetBuiltinMCPServerEnabled(true); err != nil {
		t.Fatal(err)
	}
	st := svc.MCPServerStatus()
	if !st.Running || !strings.HasSuffix(st.Addr, ":"+strconv.Itoa(port)) {
		t.Fatalf("start status = %+v, want running on port %d", st, port)
	}
	if !store.Config.AI.MCPServer.Enabled {
		t.Fatal("start must persist AI.MCPServer.Enabled=true")
	}
	if changes != 1 {
		t.Fatalf("listener calls after start = %d, want 1", changes)
	}

	if err := svc.SetBuiltinMCPServerEnabled(false); err != nil {
		t.Fatal(err)
	}
	st = svc.MCPServerStatus()
	if st.Running {
		t.Fatalf("stop status = %+v, want stopped", st)
	}
	if store.Config.AI.MCPServer.Enabled {
		t.Fatal("stop must persist AI.MCPServer.Enabled=false")
	}
	if changes != 2 {
		t.Fatalf("listener calls after stop = %d, want 2", changes)
	}
}

func TestSetBuiltinMCPServerEnabledStartFailureKeepsDisabled(t *testing.T) {
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	port := blocker.Addr().(*net.TCPAddr).Port

	store := &config.Store{Config: &config.Config{
		AI: ai.Config{MCPServer: ai.MCPServerConfig{Port: port, Enabled: false}},
	}}
	svc := New(Deps{Store: store, Logger: zap.NewNop()})
	t.Cleanup(svc.ShutdownMCP)

	err = svc.SetBuiltinMCPServerEnabled(true)
	if err == nil {
		t.Fatal("start on an occupied port must fail")
	}
	st := svc.MCPServerStatus()
	if st.Running {
		t.Fatalf("failed start status = %+v, want not running", st)
	}
	if st.Err == "" {
		t.Fatal("failed start must record the runtime error")
	}
	if store.Config.AI.MCPServer.Enabled {
		t.Fatal("failed start must not persist Enabled=true")
	}
}

func freeLoopbackPort(t *testing.T) int {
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
