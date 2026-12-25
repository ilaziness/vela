package mcpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/ilaziness/vela/internal/ai"
)

func TestStartDisabled(t *testing.T) {
	s := New(Deps{})
	if err := s.Start(context.Background(), ai.MCPServerConfig{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if st.Running {
		t.Fatal("disabled server must not run")
	}
	// Idempotent: stopping again is fine.
	s.Stop()
}

func TestMCPServerConfigNormalize(t *testing.T) {
	var c ai.MCPServerConfig
	c.Normalize()
	if c.Port != ai.DefaultMCPServerPort {
		t.Fatalf("default port: %d", c.Port)
	}
	c.Port = 70000
	c.Normalize()
	if c.Port != 65535 {
		t.Fatalf("clamped port: %d", c.Port)
	}
}

func TestServeFailureMarksStoppedAndNotifies(t *testing.T) {
	changed := make(chan struct{}, 1)
	s := New(Deps{OnStatusChange: func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}})
	t.Cleanup(s.Stop)

	port := freeMCPServerPort(t)
	if err := s.Start(context.Background(), ai.MCPServerConfig{Enabled: true, Port: port}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	rt := s.rt
	s.mu.Unlock()
	if rt == nil {
		t.Fatal("started server has no runtime")
	}

	// Close the listener behind Serve to force a non-ErrServerClosed accept error.
	if err := rt.listener.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("serve failure did not notify status listeners")
	}
	st := s.Status()
	if st.Running || st.Addr != "" || st.Err == "" {
		t.Fatalf("serve failure status = %+v, want stopped with an error and no addr", st)
	}
}

func TestStaleServeFailureDoesNotAffectRestartedServer(t *testing.T) {
	s := New(Deps{})
	t.Cleanup(s.Stop)

	cfg := ai.MCPServerConfig{Enabled: true, Port: freeMCPServerPort(t)}
	if err := s.Start(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	old := s.rt
	s.mu.Unlock()
	if old == nil {
		t.Fatal("started server has no runtime")
	}

	cfg.Port = freeMCPServerPort(t)
	if err := s.Start(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	current := s.rt
	s.mu.Unlock()
	if current == old {
		t.Fatal("changed config should replace the runtime")
	}
	if s.markServeFailed(old, errors.New("stale serve failure")) {
		t.Fatal("stale runtime failure must not mark the current server stopped")
	}
	st := s.Status()
	if !st.Running || st.Addr == "" || st.Err != "" {
		t.Fatalf("status after stale failure = %+v, want running without error", st)
	}
}

func TestStatusDoesNotWaitForSlowShutdown(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }

	httpSrv := &http.Server{
		Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		}),
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := New(Deps{})
	rt := &serverRuntime{httpSrv: httpSrv, listener: ln}
	s.mu.Lock()
	s.rt = rt
	s.running = true
	s.addr = ln.Addr().String()
	s.mu.Unlock()
	t.Cleanup(s.Stop)
	t.Cleanup(unblock)

	go func() { _ = httpSrv.Serve(ln) }()
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("test request never reached the blocking handler")
	}

	stopped := make(chan struct{})
	go func() {
		s.Stop()
		close(stopped)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		statusCh := make(chan Status, 1)
		go func() { statusCh <- s.Status() }()
		select {
		case st := <-statusCh:
			if !st.Running {
				goto detached
			}
		case <-time.After(200 * time.Millisecond):
			t.Fatal("Status blocked while Stop was shutting down HTTP")
		}
		if time.Now().After(deadline) {
			t.Fatal("Stop did not mark the server stopped")
		}
		time.Sleep(time.Millisecond)
	}

detached:
	select {
	case <-stopped:
		t.Fatal("Stop returned while the test handler was still blocked")
	default:
	}

	statusCh := make(chan Status, 1)
	go func() { statusCh <- s.Status() }()
	select {
	case st := <-statusCh:
		if st.Running {
			t.Fatalf("status during stop = %+v, want stopped", st)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("Status blocked while HTTP shutdown was waiting")
	}

	unblock()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not finish after the blocked handler was released")
	}
	select {
	case <-clientDone:
	case <-time.After(3 * time.Second):
		t.Fatal("test HTTP client did not finish")
	}
}

func freeMCPServerPort(t *testing.T) int {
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
