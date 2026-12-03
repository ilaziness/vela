package app

import (
	"errors"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"
)

func newTestWindow(t *testing.T, st *State) *gui.Window {
	t.Helper()
	return gui.NewTestWindow(t, gui.WindowCfg{Width: 800, Height: 600, State: st})
}

func TestMarkDisconnectedKeepsTab(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{
			{ID: "t1", Kind: TabSession, Title: "box", SessID: "s1", Status: TabStatusConnected},
			{ID: "t2", Kind: TabConnect, Status: TabStatusIdle},
		},
	}
	w := newTestWindow(t, st)
	c := &Controller{}

	c.markDisconnected(w, "s1")

	if len(st.Tabs) != 2 {
		t.Fatalf("tab count = %d, want the tab kept", len(st.Tabs))
	}
	tab := st.TabByID("t1")
	if tab == nil {
		t.Fatal("session tab was removed")
	}
	if tab.SessID != "" {
		t.Fatalf("SessID = %q, want cleared", tab.SessID)
	}
	if tab.Status != TabStatusDisconnected {
		t.Fatalf("status = %v, want disconnected", tab.Status)
	}
	if tab.Kind != TabSession {
		t.Fatalf("kind = %v, want session", tab.Kind)
	}
	if st.ActiveTab != "t1" {
		t.Fatalf("active tab = %q, want unchanged", st.ActiveTab)
	}

	// A second exit for the same session (Term.Close fires it too) is a no-op.
	tab.Status = TabStatusIdle
	c.markDisconnected(w, "s1")
	if tab := st.TabByID("t1"); tab.Status != TabStatusIdle {
		t.Fatalf("second exit changed a detached tab: %v", tab.Status)
	}
}

func TestMarkDisconnectedUnknownSession(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{{ID: "t1", Kind: TabSession, SessID: "s1", Status: TabStatusConnected}},
	}
	w := newTestWindow(t, st)
	c := &Controller{}

	c.markDisconnected(w, "other")

	if tab := st.TabByID("t1"); tab.SessID != "s1" || tab.Status != TabStatusConnected {
		t.Fatalf("unrelated session touched: %+v", *tab)
	}
}

func TestMarkDisconnectedWhileClosing(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{{ID: "t1", Kind: TabSession, SessID: "s1", Status: TabStatusConnected}},
	}
	w := newTestWindow(t, st)
	c := &Controller{closing: true}

	c.markDisconnected(w, "s1")

	if len(st.Tabs) != 1 || st.Tabs[0].SessID != "s1" {
		t.Fatalf("shutdown path mutated tabs: %+v", st.Tabs)
	}
}

func TestShutdownIsIdempotent(t *testing.T) {
	calls := 0
	c := &Controller{}
	c.SetShutdown(func() { calls++ })

	c.Shutdown()
	c.Shutdown()

	if calls != 1 {
		t.Fatalf("onClose called %d times, want 1", calls)
	}
}

func TestDialFailedRestoresDot(t *testing.T) {
	err := errors.New("dial refused")
	t.Run("session with reconnect stays disconnected", func(t *testing.T) {
		st := &State{
			ActiveTab: "t1",
			Tabs:      []Tab{{ID: "t1", Kind: TabSession, Status: TabStatusConnecting}},
		}
		w := newTestWindow(t, st)
		c := &Controller{logger: zap.NewNop(), reconnect: map[string]reconnectReq{}}
		req := reconnectReq{bookmarkID: "b1"}
		c.dialFailed(w, paneRef{tabID: "t1", pane: -1}, err, req)
		tab := st.TabByID("t1")
		if tab.Status != TabStatusDisconnected {
			t.Fatalf("status = %v, want disconnected", tab.Status)
		}
		if tab.ConnErr != "dial refused" {
			t.Fatalf("ConnErr = %q", tab.ConnErr)
		}
	})
	t.Run("form without req goes idle", func(t *testing.T) {
		st := &State{
			ActiveTab: "t1",
			Tabs:      []Tab{{ID: "t1", Kind: TabConnect, Status: TabStatusConnecting}},
		}
		w := newTestWindow(t, st)
		c := &Controller{logger: zap.NewNop()}
		c.dialFailed(w, paneRef{tabID: "t1", pane: -1}, err, reconnectReq{})
		tab := st.TabByID("t1")
		if tab.Status != TabStatusIdle {
			t.Fatalf("status = %v, want idle", tab.Status)
		}
		if tab.ConnErr != "" {
			t.Fatalf("ConnErr = %q, want empty", tab.ConnErr)
		}
	})
}

func TestDialFailedUnknownTab(t *testing.T) {
	st := &State{ActiveTab: "", Tabs: []Tab{{ID: "t1", Kind: TabSession, Status: TabStatusConnecting}}}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}

	c.dialFailed(w, paneRef{pane: -1}, errors.New("boom"), reconnectReq{})

	if tab := st.TabByID("t1"); tab.Status != TabStatusConnecting {
		t.Fatalf("unrelated tab touched: %v", tab.Status)
	}
}
