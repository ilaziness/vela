package app

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/secret"
	"github.com/ilaziness/vela/internal/usererr"
	"github.com/ilaziness/vela/ui/errtext"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	idleLockInputID    = "idle-lock-password"
	idleLockWatchEvery = 250 * time.Millisecond
	// Same content width as vaultprompt so the password field matches.
	idleLockFormWidth float32 = 420
)

// idleLocker tracks main-window idle time and owns the window-sized lock overlay.
// Fields are guarded by Controller.mu.
type idleLocker struct {
	enabled bool
	timeout time.Duration
	locked  bool

	lastActivity time.Time
	timer        *time.Timer
	watchTimer   *time.Timer

	verifying bool
	password  string

	// Test hooks; newIdleLocker sets wall clock / AfterFunc.
	now      func() time.Time
	schedule func(d time.Duration, fn func()) *time.Timer
}

func newIdleLocker() *idleLocker {
	return &idleLocker{
		now: time.Now,
		schedule: func(d time.Duration, fn func()) *time.Timer {
			return time.AfterFunc(d, fn)
		},
	}
}

// IdleLocked reports whether the main window is currently locked.
func (c *Controller) IdleLocked() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.idle != nil && c.idle.locked
}

// NoteActivity resets the idle timer. Safe from the UI thread and term hooks.
func (c *Controller) NoteActivity() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idle == nil || !c.idle.enabled || c.idle.locked {
		return
	}
	c.idle.touchLocked()
	c.rescheduleIdleLocked()
}

// SyncIdleLock reloads idle-lock settings from the store and restarts the timer.
func (c *Controller) SyncIdleLock() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncIdleLockLocked()
}

func (c *Controller) syncIdleLockLocked() {
	if c.idle == nil {
		c.idle = newIdleLocker()
	}
	l := c.idle
	var g config.GeneralConfig
	if c.store != nil && c.store.Config != nil {
		g = c.store.Config.General
	}
	if !g.IdleLock || !config.IdleLockTimeoutOK(g.IdleLockMinutes) {
		if g.IdleLock {
			c.logger.Warn("idle lock enabled with invalid timeout; timer not started",
				zap.Int("minutes", g.IdleLockMinutes))
		}
		l.enabled = false
		l.stopIdleTimerLocked()
		// Keep watchTimer if already locked so the overlay can be restored
		// until the user unlocks; then finishIdleUnlock clears it.
		if !l.locked {
			l.stopWatchTimerLocked()
		}
		return
	}
	l.enabled = true
	l.timeout = time.Duration(g.IdleLockMinutes) * time.Minute
	if !l.locked {
		l.touchLocked()
		c.rescheduleIdleLocked()
	}
}

func (l *idleLocker) touchLocked() {
	l.lastActivity = l.now()
}

func (l *idleLocker) stopIdleTimerLocked() {
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
}

func (l *idleLocker) stopWatchTimerLocked() {
	if l.watchTimer != nil {
		l.watchTimer.Stop()
		l.watchTimer = nil
	}
}

func (l *idleLocker) stopTimersLocked() {
	l.stopIdleTimerLocked()
	l.stopWatchTimerLocked()
}

func (c *Controller) rescheduleIdleLocked() {
	l := c.idle
	if l == nil {
		return
	}
	l.stopIdleTimerLocked()
	if !l.enabled || l.locked || l.timeout <= 0 {
		return
	}
	elapsed := l.now().Sub(l.lastActivity)
	remain := l.timeout - elapsed
	if remain < 0 {
		remain = 0
	}
	l.timer = l.schedule(remain, func() {
		c.onIdleTimeout()
	})
}

func (c *Controller) onIdleTimeout() {
	c.mu.Lock()
	l := c.idle
	w := c.win
	store := c.store
	if l == nil || !l.enabled || l.locked || w == nil {
		c.mu.Unlock()
		return
	}
	if store == nil || store.Config == nil || !store.Config.General.IdleLock ||
		!config.IdleLockTimeoutOK(store.Config.General.IdleLockMinutes) {
		l.enabled = false
		c.mu.Unlock()
		return
	}
	elapsed := l.now().Sub(l.lastActivity)
	if elapsed < l.timeout {
		c.rescheduleIdleLocked()
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	w.QueueCommand(func(win *gui.Window) {
		c.enterIdleLock(win)
	})
}

func (c *Controller) enterIdleLock(w *gui.Window) {
	c.mu.Lock()
	l := c.idle
	store := c.store
	if l == nil || !l.enabled || l.locked {
		c.mu.Unlock()
		return
	}
	dir := ""
	if store != nil {
		dir = store.UserDataDir()
	}
	c.mu.Unlock()

	ct, err := secret.LoadVerifierCiphertext(dir)
	if err != nil || ct == "" {
		c.logger.Warn("idle lock skipped: master-password verifier missing", zap.Error(err))
		// Keep the timer alive so a later-created verifier can still lock.
		c.mu.Lock()
		if c.idle != nil && c.idle.enabled && !c.idle.locked {
			c.idle.touchLocked()
			c.rescheduleIdleLocked()
		}
		c.mu.Unlock()
		return
	}

	c.mu.Lock()
	if l.locked || !l.enabled {
		c.mu.Unlock()
		return
	}
	l.locked = true
	l.password = ""
	l.verifying = false
	l.stopIdleTimerLocked()
	c.mu.Unlock()

	c.showIdleLockDialog(w)
	c.startIdleLockWatch(w)
}

func (c *Controller) startIdleLockWatch(w *gui.Window) {
	c.mu.Lock()
	l := c.idle
	if l == nil {
		c.mu.Unlock()
		return
	}
	l.stopWatchTimerLocked()
	l.watchTimer = l.schedule(idleLockWatchEvery, func() {
		w.QueueCommand(func(win *gui.Window) {
			c.ensureIdleLockDialog(win)
		})
	})
	c.mu.Unlock()
}

func (c *Controller) ensureIdleLockDialog(w *gui.Window) {
	c.mu.Lock()
	l := c.idle
	if l == nil || !l.locked {
		if l != nil {
			l.stopWatchTimerLocked()
		}
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	if !w.DialogIsVisible() {
		c.showIdleLockDialog(w)
	}
	c.startIdleLockWatch(w)
}

func (c *Controller) showIdleLockDialog(w *gui.Window) {
	c.mu.Lock()
	if c.idle == nil || !c.idle.locked {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	ww, wh := w.WindowSize()
	width := float32(ww)
	height := float32(wh)
	if width < 1 {
		width = 800
	}
	if height < 1 {
		height = 600
	}
	th := gui.CurrentTheme()
	// Cover the whole main window (not OS fullscreen). The unlock form
	// inside matches vaultprompt width/input style.
	w.Dialog(gui.DialogCfg{
		DialogType:     gui.DialogCustom,
		Title:          i18n.T("idle_lock.title"),
		Width:          width,
		Height:         height,
		Color:          th.ColorBackground,
		EscapeDisabled: true,
		FocusID:        idleLockInputID,
		OnCancelNo:     func(*gui.Window) {},
		CustomView: func(*gui.Window) gui.View {
			c.mu.Lock()
			pwd := ""
			busy := false
			if c.idle != nil {
				pwd = c.idle.password
				busy = c.idle.verifying
			}
			c.mu.Unlock()
			form := []gui.View{
				gui.Text(gui.TextCfg{
					Text:      i18n.T("idle_lock.body"),
					TextStyle: th.TextStyleBody,
					Mode:      gui.TextModeWrap,
					Sizing:    gui.FillFit,
				}),
				gui.Input(gui.InputCfg{
					ID:          idleLockInputID,
					Text:        pwd,
					Placeholder: i18n.T("password.placeholder"),
					IsPassword:  true,
					Sizing:      gui.FillFit,
					Disabled:    busy,
					OnTextChanged: func(v string, ctx gui.EventCtx) {
						c.mu.Lock()
						if c.idle != nil {
							c.idle.password = v
						}
						c.mu.Unlock()
						ctx.Consume()
					},
					OnEnter: func(ctx gui.EventCtx) {
						ctx.Consume()
						c.tryUnlockIdle(ctx.Window)
					},
				}),
				gui.Row(layout.Flush(gui.ContainerCfg{
					Sizing:  gui.FillFit,
					Spacing: gui.SpacingMedium,
					HAlign:  gui.HAlignEnd,
					Content: []gui.View{
						gui.Button(gui.ButtonCfg{
							ID:       "idle-lock-unlock",
							Variant:  gui.ButtonPrimary,
							Label:    i18n.T("idle_lock.unlock"),
							Disabled: busy || pwd == "",
							OnClick: func(ctx gui.EventCtx) {
								ctx.Consume()
								c.tryUnlockIdle(ctx.Window)
							},
						}),
					},
				})),
			}
			return gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing: gui.FillFill,
				Color:  th.ColorBackground,
				HAlign: gui.HAlignCenter,
				VAlign: gui.VAlignMiddle,
				Content: []gui.View{
					gui.Column(layout.Flush(gui.ContainerCfg{
						Sizing:  gui.FitFit,
						Width:   idleLockFormWidth,
						Spacing: gui.SpacingMedium,
						Content: form,
					})),
				},
			}))
		},
	})
}

func (c *Controller) tryUnlockIdle(w *gui.Window) {
	c.mu.Lock()
	l := c.idle
	store := c.store
	vault := c.vault
	if l == nil || !l.locked || l.verifying {
		c.mu.Unlock()
		return
	}
	// Keep the password verbatim (same as vaultprompt); only reject empty.
	pw := l.password
	if pw == "" {
		c.mu.Unlock()
		return
	}
	dir := ""
	if store != nil {
		dir = store.UserDataDir()
	}
	l.verifying = true
	c.mu.Unlock()

	go func() {
		ct, err := secret.LoadVerifierCiphertext(dir)
		if err == nil {
			if ct == "" {
				err = usererr.Coded("error.password_invalid", "Invalid password")
			} else if err = secret.CheckPassword(ct, pw); err != nil {
				err = usererr.Coded("error.password_invalid", "Invalid password")
			}
		}
		w.QueueCommand(func(win *gui.Window) {
			c.mu.Lock()
			if c.idle != nil {
				c.idle.verifying = false
			}
			c.mu.Unlock()
			if err != nil {
				win.Toast(gui.ToastCfg{
					Body:     errtext.Text(err),
					Severity: gui.ToastError,
					Duration: 4 * time.Second,
				})
				return
			}
			if vault != nil {
				vault.Set(pw)
			}
			c.finishIdleUnlock(win)
		})
	}()
}

func (c *Controller) finishIdleUnlock(w *gui.Window) {
	c.mu.Lock()
	l := c.idle
	if l == nil || !l.locked {
		c.mu.Unlock()
		return
	}
	l.stopTimersLocked()
	l.locked = false
	l.password = ""
	l.verifying = false
	l.touchLocked()
	c.rescheduleIdleLocked()
	c.mu.Unlock()

	w.DialogDismiss()
}

// IdleActivityEvent reports whether e is user activity that should reset the timer.
func IdleActivityEvent(e *gui.Event) bool {
	switch e.Type {
	case gui.EventKeyDown, gui.EventKeyUp, gui.EventChar,
		gui.EventMouseDown, gui.EventMouseUp, gui.EventMouseScroll, gui.EventMouseMove,
		gui.EventTouchesBegan, gui.EventTouchesMoved, gui.EventTouchesEnded,
		gui.EventClipboardPasted, gui.EventFileDropped, gui.EventScrollBegan:
		return true
	default:
		return false
	}
}

// RefreshIdleLockDialog rebuilds the window-sized lock overlay after a resize.
func (c *Controller) RefreshIdleLockDialog(w *gui.Window) {
	if w == nil || !c.IdleLocked() {
		return
	}
	c.showIdleLockDialog(w)
}
