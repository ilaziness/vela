package serial

import "testing"

func newTrackedSession(m *Manager, id, device string) *Session {
	sess := &Session{
		id:         id,
		device:     device,
		outputChan: make(chan []byte, 1),
		stopOutput: make(chan struct{}),
		manager:    m,
	}
	m.sessions.Store(id, sess)
	m.devices.Store(device, id)
	return sess
}

func TestSessionCloseDropsManagerEntry(t *testing.T) {
	m := NewManager(nil)
	sess := newTrackedSession(m, "s1", "COM-TEST")

	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	if m.HasSession("s1") {
		t.Fatal("closed session still in manager")
	}
	if _, ok := m.devices.Load("COM-TEST"); ok {
		t.Fatal("device still reserved after close")
	}
	if _, loaded := m.devices.LoadOrStore("COM-TEST", "s-next"); loaded {
		t.Fatal("device still busy for a new session")
	}

	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	if m.HasSession("s1") {
		t.Fatal("second close resurrected session")
	}
}

func TestSessionCloseWithoutManager(t *testing.T) {
	sess := &Session{
		id:         "s2",
		outputChan: make(chan []byte, 1),
		stopOutput: make(chan struct{}),
	}
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCloseAllAfterSessionClose(t *testing.T) {
	m := NewManager(nil)
	live := newTrackedSession(m, "live", "COM-A")
	other := newTrackedSession(m, "other", "COM-B")

	if err := live.Close(); err != nil {
		t.Fatal(err)
	}
	m.CloseAll()
	if m.HasSession("live") || m.HasSession("other") {
		t.Fatal("CloseAll left a session behind")
	}
	if _, ok := m.devices.Load("COM-B"); ok {
		t.Fatal("CloseAll left a device reserved")
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
}
