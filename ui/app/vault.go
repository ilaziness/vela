package app

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/vaultcheck"
	"github.com/ilaziness/vela/ui/errtext"
	"github.com/ilaziness/vela/ui/vaultprompt"
)

// vaultJob is an action waiting on the shared unlock dialog.
type vaultJob struct {
	run   func(*gui.Window)
	abort func(*gui.Window)
}

// withVault runs fn once the process vault has a password. If locked,
// shows the shared window-modal unlock dialog (see vaultprompt).
// Cancel runs onAbort. The rest of the window is blocked until dismiss.
func (c *Controller) withVault(w *gui.Window, reason string, fn func(*gui.Window), onAbort func(*gui.Window)) {
	if w == nil || fn == nil {
		return
	}
	c.mu.Lock()
	vault := c.vault
	store := c.store
	c.mu.Unlock()
	if vault == nil || store == nil {
		if onAbort != nil {
			onAbort(w)
		}
		return
	}
	if _, err := vault.Get(); err == nil {
		fn(w)
		return
	}
	c.mu.Lock()
	c.vaultJobs = append(c.vaultJobs, vaultJob{run: fn, abort: onAbort})
	c.mu.Unlock()
	c.ensureVaultUnlockDialog(w, reason)
}

// ensureVaultUnlockDialog shows at most one window-modal unlock dialog.
// Callers must have already queued the waiter in vaultWaiting / vaultJobs.
func (c *Controller) ensureVaultUnlockDialog(w *gui.Window, reason string) {
	c.mu.Lock()
	vault := c.vault
	store := c.store
	db := c.db
	already := c.vaultUnlocking
	if !already {
		c.vaultUnlocking = true
	}
	c.mu.Unlock()
	if already || vault == nil || store == nil {
		return
	}
	cfg := vaultprompt.UnlockCfg{
		Vault:       vault,
		UserDataDir: store.UserDataDir(),
		Reason:      reason,
		OnUnlocked: func(win *gui.Window) {
			c.finishVaultUnlock(win)
		},
		OnFail: func(win *gui.Window, err error) {
			// Wrong password: dialog stays open (Validate). Toast only.
			win.Toast(gui.ToastCfg{
				Body:     errtext.Text(err),
				Severity: gui.ToastError,
				Duration: 4 * time.Second,
			})
		},
		OnCancel: func(win *gui.Window) {
			c.cancelVaultUnlock(win)
		},
	}
	if vaultcheck.HasEncryptedSecrets(store, db) {
		cfg.Probe = func(pw string) bool {
			return vaultcheck.ProbePassword(store, db, pw)
		}
	}
	vaultprompt.Unlock(w, cfg)
}

func runVaultJobs(w *gui.Window, jobs []vaultJob, ok bool) {
	for _, job := range jobs {
		if ok {
			if job.run != nil {
				job.run(w)
			}
			continue
		}
		if job.abort != nil {
			job.abort(w)
		}
	}
}
