package app

import (
	"sync"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/config"
)

func TestIdleLockerSchedulesAndResets(t *testing.T) {
	c := NewController(nil, nil, nil)
	store := &config.Store{Config: config.Default()}
	store.Config.General.IdleLock = true
	store.Config.General.IdleLockMinutes = 1
	c.store = store

	var (
		mu       sync.Mutex
		callback func()
		delay    time.Duration
	)
	now := time.Unix(1_000, 0)
	c.idle.now = func() time.Time { return now }
	c.idle.schedule = func(d time.Duration, fn func()) *time.Timer {
		mu.Lock()
		delay = d
		callback = fn
		mu.Unlock()
		return time.NewTimer(time.Hour)
	}

	c.SyncIdleLock()
	if !c.idle.enabled {
		t.Fatal("idle lock should be enabled")
	}
	mu.Lock()
	if delay != time.Minute || callback == nil {
		mu.Unlock()
		t.Fatalf("schedule delay=%v callback nil=%v", delay, callback == nil)
	}
	mu.Unlock()

	before := c.idle.lastActivity
	now = now.Add(10 * time.Second)
	c.NoteActivity()
	if !c.idle.lastActivity.After(before) {
		t.Fatal("NoteActivity should advance lastActivity")
	}
	mu.Lock()
	if delay != time.Minute {
		mu.Unlock()
		t.Fatalf("after reset, remain should be full timeout, got %v", delay)
	}
	mu.Unlock()
}

func TestIdleLockerDisabledStopsTimer(t *testing.T) {
	c := NewController(nil, nil, nil)
	store := &config.Store{Config: config.Default()}
	store.Config.General.IdleLock = true
	store.Config.General.IdleLockMinutes = 5
	c.store = store

	scheduled := 0
	c.idle.schedule = func(d time.Duration, fn func()) *time.Timer {
		scheduled++
		return time.NewTimer(time.Hour)
	}
	c.SyncIdleLock()
	if scheduled == 0 {
		t.Fatal("expected timer schedule")
	}
	store.Config.General.IdleLock = false
	c.SyncIdleLock()
	if c.idle.enabled {
		t.Fatal("idle lock should be disabled")
	}
	if c.idle.timer != nil {
		t.Fatal("timer should be cleared")
	}
}

func TestIdleLockerInvalidMinutesNoStart(t *testing.T) {
	c := NewController(nil, nil, nil)
	store := &config.Store{Config: config.Default()}
	store.Config.General.IdleLock = true
	store.Config.General.IdleLockMinutes = 99
	c.store = store
	c.SyncIdleLock()
	if c.idle.enabled {
		t.Fatal("invalid minutes must not enable timer")
	}
}

func TestIdleActivityEvent(t *testing.T) {
	if !IdleActivityEvent(&gui.Event{Type: gui.EventChar}) {
		t.Fatal("char should count")
	}
	if IdleActivityEvent(&gui.Event{Type: gui.EventResized}) {
		t.Fatal("resize should not count")
	}
	if IdleActivityEvent(&gui.Event{Type: gui.EventFocused}) {
		t.Fatal("focus should not count")
	}
}

func TestNoteActivityIgnoredWhenLocked(t *testing.T) {
	c := NewController(nil, nil, nil)
	store := &config.Store{Config: config.Default()}
	store.Config.General.IdleLock = true
	store.Config.General.IdleLockMinutes = 5
	c.store = store
	c.SyncIdleLock()
	c.idle.locked = true
	before := c.idle.lastActivity
	c.NoteActivity()
	if c.idle.lastActivity != before {
		t.Fatal("locked idle must ignore activity")
	}
}
