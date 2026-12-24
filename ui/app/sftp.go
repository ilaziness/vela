package app

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/localfs"
	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/internal/system"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/internal/transfer"
	"github.com/ilaziness/vela/ui/errtext"
	"github.com/ilaziness/vela/ui/layout"
)

// SFTPPanelID is the go-gui focus/effective ID of the SFTP panel
// root. OpenSFTP moves keyboard focus here: without it go-gui's
// focus fixup would park focus on the first tab stop (the quick
// connect refresh button) once the terminal releases focus.
const SFTPPanelID = "sftp-panel"

// SetSFTP binds the SFTP manager. edits is created by NewController.
func (c *Controller) SetSFTP(mgr *sftp.Manager) {
	c.mu.Lock()
	c.sftpMgr = mgr
	c.mu.Unlock()
}

// SFTPManager exposes the manager for tests and wiring.
func (c *Controller) SFTPManager() *sftp.Manager {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sftpMgr
}

// OnTerminalCwd follows the interactive shell's cwd for the remote
// pane. Called from the SSH layer; hops to the UI thread.
func (c *Controller) OnTerminalCwd(sessionID, dir string) {
	w := c.Window()
	if w == nil {
		return
	}
	w.QueueCommand(func(w *gui.Window) {
		st := gui.State[State](w)
		s := st.SFTP[sessionID]
		if s == nil || !s.RemoteReady || s.Status != SFTPReady {
			return
		}
		tab := st.TabBySessID(sessionID)
		if tab == nil || !tab.SFTPOpen {
			return
		}
		if dir == "" || dir == s.RemoteDir || s.RemoteNav != "" {
			return
		}
		if !strings.HasPrefix(dir, "/") {
			return
		}
		c.refreshRemote(w, sessionID, dir)
	})
}

// OnSFTPQueued toasts after transfers were enqueued.
func (c *Controller) OnSFTPQueued(sessionID string, count int) {
	c.toast(gui.ToastInfo, "", i18n.Tf("transfer.added_n", count))
}

// OnTransferProgress merges live transfer progress into the panel
// state and refreshes panes when a transfer finishes.
func (c *Controller) OnTransferProgress(p transfer.ProgressData) {
	w := c.Window()
	if w == nil {
		return
	}
	w.QueueCommand(func(w *gui.Window) {
		st := gui.State[State](w)
		if st.TabBySessID(p.SessionID) == nil {
			return
		}
		c.mu.Lock()
		c.transfers[p.SessionID] = transferUpsert(c.transfers[p.SessionID], p)
		c.mu.Unlock()
		// The panel reads TransferSnapshot during View generation, so a
		// layout refresh is required for the new percent/rate to show.
		w.InvalidateLayout()
		if p.Done {
			c.refreshAfterTransfer(w, p.SessionID)
		}
	})
}

// ToggleSFTP opens or closes the panel for a tab (tool rail entry).
func (c *Controller) ToggleSFTP(w *gui.Window, tabID string) {
	st := gui.State[State](w)
	tab := st.TabByID(tabID)
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return
	}
	if tab.Protocol != termio.ProtocolSSH {
		c.SetStatus(i18n.T("sftp.unsupported"))
		return
	}
	if tab.SFTPOpen {
		c.CloseSFTP(w, tabID)
		return
	}
	c.OpenSFTP(w, tabID)
}

// SSHHostControls reports whether the active pane is an SSH login
// shell. PTY-exec panes (docker logs/exec) share ProtocolSSH but must
// not expose host tools (SFTP, docker, tunnel, perf, transfer).
func SSHHostControls(tab *Tab) bool {
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" || tab.Protocol != termio.ProtocolSSH {
		return false
	}
	if len(tab.Panes) == 0 {
		return true
	}
	idx := tab.ActivePane
	if idx < 0 || idx >= len(tab.Panes) {
		idx = 0
	}
	return tab.Panes[idx].ExecCmd == ""
}

// SFTPControls reports whether the tab may show the SFTP panel.
func SFTPControls(tab *Tab) bool {
	return SSHHostControls(tab)
}

// SFTPSurfaceActive reports whether the shell should keep the SFTP
// cover/collapse tree mounted: logically open, or still fading out.
func SFTPSurfaceActive(st *State, tab *Tab) bool {
	if tab == nil || tab.SessID == "" {
		return false
	}
	if tab.SFTPOpen {
		return true
	}
	if s := st.SFTP[tab.SessID]; s != nil && s.Fade > 0.001 {
		return true
	}
	return false
}

// SFTPCoversStage reports whether the SFTP panel is stacked over the
// terminal. When the local pane is collapsed the remote pane sits
// beside the terminal, so the stage stays interactive. Only a
// logically-open panel blocks term focus; a close-fade must not.
func SFTPCoversStage(st *State, tab *Tab) bool {
	if tab == nil || !tab.SFTPOpen {
		return false
	}
	if s := st.SFTP[tab.SessID]; s != nil && s.LocalCollapsed {
		return false
	}
	return true
}

func sftpFadeAnimID(sessID string) string {
	return "sftp-fade-" + sessID
}

func sftpLocalFadeAnimID(sessID string) string {
	return "sftp-local-fade-" + sessID
}

// SFTPLocalFadeAnimID exposes the local pane fade's animation ID so the
// pane can tell a live fade from a resting pane.
func SFTPLocalFadeAnimID(sessID string) string { return sftpLocalFadeAnimID(sessID) }

// SFTPFadeAnimID exposes the fade's animation ID so the shell can tell
// a live fade from a resting surface without duplicating the key.
func SFTPFadeAnimID(sessID string) string { return sftpFadeAnimID(sessID) }

// SFTPCollapsedPanelWidth is the remote-only panel width. It matches the
// remote pane of the dual-pane layout exactly, so collapsing the local
// pane leaves the remote pane the width it already had instead of
// widening it into the space the local pane and transfer column gave
// up. overhead is the dual-pane chrome the remote pane does not span
// (the transfer column and both 1px dividers); the panel adds no padding
// of its own in either layout, so the pane width is the panel width.
func SFTPCollapsedPanelWidth(stageWidth, overhead float32) float32 {
	if stageWidth <= 0 {
		return 0
	}
	w := (stageWidth - overhead) / 2
	if w < 0 {
		return 0
	}
	return w
}

// NoteSFTPStageWidth records the stage width the SFTP panel is laid out
// in. Collapsed mode derives its fixed pane width from it, so the value
// must come from the laid-out frame rather than from a window query
// (chrome and docked sidebars shrink the stage below the window width).
func NoteSFTPStageWidth(w *gui.Window, width float32) {
	if width <= 0 {
		return
	}
	st := gui.State[State](w)
	if st.SFTPStageWidth == width {
		return
	}
	st.SFTPStageWidth = width
}

// OpenSFTP shows the panel for the tab's session. Opening SFTP closes
// other right tool panels (mutual exclusivity). When a tool panel is
// already showing, the switch is sequenced like a tool A→B switch: the
// tool collapses first, then SFTP opens. The terminal keeps running;
// focus follows placeSFTPFocus. Cover-stage and local-collapsed layouts
// stay in the shell; only the toggle is unified.
func (c *Controller) OpenSFTP(w *gui.Window, tabID string) {
	st := gui.State[State](w)
	tab := st.TabByID(tabID)
	if tab == nil || !SFTPControls(tab) {
		return
	}
	// Already mounted (the panel's retry button re-opens it): there is
	// no slide to sequence, so skip the switch delay.
	if tab.SFTPOpen {
		tab.PendingTool = PanelNone
		w.AnimationRemove(toolSwitchAnimID(tabID))
		c.openSFTPNow(w, tab)
		return
	}
	// A tool panel owns the slot: let it slide out before the SFTP
	// surface fades in, so the switch is not an instant swap.
	if ActiveRightPanel(tab) != PanelNone {
		closeToolPanels(tab)
		c.afterToolSlideOut(w, tabID, PanelSFTP, func(win *gui.Window, t *Tab) {
			c.openSFTPNow(win, t)
		})
		return
	}
	tab.PendingTool = PanelNone
	w.AnimationRemove(toolSwitchAnimID(tabID))
	c.openSFTPNow(w, tab)
}

// openSFTPNow mounts the panel immediately and fades it in.
func (c *Controller) openSFTPNow(w *gui.Window, tab *Tab) {
	st := gui.State[State](w)
	sessID := tab.SessID
	s := st.SFTP[sessID]
	if s == nil {
		s = newSFTPState(tab.OwnerKey, c.initialLocalDir())
		// A fresh panel starts transparent: the surface is created on
		// this open, so it has to fade in instead of popping. A reopened
		// panel keeps whatever the close fade left and fades from there.
		s.Fade = 0
		st.SFTP[sessID] = s
	}
	// A fade cut short by a previous close settles here: drop the stale
	// tween and put the pane back at rest, so the next toggle starts from
	// a known opacity instead of a frozen mid-fade value.
	w.AnimationRemove(sftpLocalFadeAnimID(sessID))
	if s.LocalCollapsing {
		s.settleLocalCollapse()
	} else {
		s.LocalFade = 1
	}
	closeToolPanels(tab)
	tab.SFTPOpen = true
	w.AnimationRemove(sftpFadeAnimID(sessID))
	c.fadeInSFTP(w, sessID)
	c.placeSFTPFocus(w, st, sessID)
	ownerKey := s.OwnerKey
	go c.initSFTP(w, sessID, ownerKey)
}

// fadeInSFTP tweens the surface opacity up from its current value so an
// open is soft rather than a hard mount.
func (c *Controller) fadeInSFTP(w *gui.Window, sessID string) {
	s := gui.State[State](w).SFTP[sessID]
	if s == nil {
		return
	}
	from := s.Fade
	if from >= 0.999 {
		return
	}
	tweenSFTPOpacity(w, sftpFadeAnimID(sessID), from, 1, setSFTPFade(sessID), nil)
}

// setSFTPFade is the tween writer of the surface opacity.
func setSFTPFade(sessID string) func(float32, *gui.Window) {
	return func(v float32, win *gui.Window) {
		if ss := gui.State[State](win).SFTP[sessID]; ss != nil {
			ss.Fade = v
		}
	}
}

// placeSFTPFocus parks the keyboard for the current SFTP layout.
// Collapsed mode leaves the terminal focused so it stays usable beside
// the remote pane. Covering mode releases the terminal — an unfocused
// term drops its focusable ID, and go-gui would otherwise park focus
// on the first tab stop — and claims the panel so Escape still closes it.
func (c *Controller) placeSFTPFocus(w *gui.Window, st *State, sessID string) {
	if s := st.SFTP[sessID]; s != nil && s.LocalCollapsed {
		c.focusActiveTerm(st)
		return
	}
	if tm := c.TermFor(sessID); tm != nil {
		tm.SetFocused(false)
	}
	w.SetFocus(SFTPPanelID)
}

// CloseSFTP hides the panel and returns focus to the terminal.
// The cover/collapse surface stays mounted while Fade tweens to 0 so
// tool exclusivity is not a hard unmount cut.
func (c *Controller) CloseSFTP(w *gui.Window, tabID string) {
	st := gui.State[State](w)
	tab := st.TabByID(tabID)
	if tab == nil {
		return
	}
	tab.SFTPOpen = false
	tab.PendingTool = PanelNone
	w.AnimationRemove(toolSwitchAnimID(tabID))
	if tab.SessID != "" {
		clearSFTPViewer(st, tab.SessID)
		c.focusActiveTerm(st)
		c.startSFTPFadeOut(w, st, tab.SessID)
	}
}

func (c *Controller) startSFTPFadeOut(w *gui.Window, st *State, sessID string) {
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	from := s.Fade
	if from <= 0 {
		from = 1
	}
	s.Fade = from
	tweenSFTPOpacity(w, sftpFadeAnimID(sessID), from, 0, setSFTPFade(sessID), func(win *gui.Window) {
		if ss := gui.State[State](win).SFTP[sessID]; ss != nil {
			ss.Fade = 0
		}
	})
}

// tweenSFTPOpacity runs one panel opacity tween. A running fade with the
// same ID is replaced, so fades in opposite directions never stack.
func tweenSFTPOpacity(w *gui.Window, animID string, from, to float32, onValue func(float32, *gui.Window), done func(*gui.Window)) {
	w.AnimationRemove(animID)
	w.AnimationAdd(&gui.TweenAnimation{
		AnimID:   animID,
		From:     from,
		To:       to,
		Duration: layout.FadeDuration,
		Easing:   layout.FadeEasing,
		OnValue:  onValue,
		OnDone:   done,
	})
}

// initSFTP connects the SFTP client and loads both panes. Runs on a
// goroutine; results land via QueueCommand.
func (c *Controller) initSFTP(w *gui.Window, sessID, ownerKey string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	if err := mgr.Connect(sessID, ownerKey); err != nil {
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			s := st.SFTP[sessID]
			if s == nil {
				return
			}
			s.Status = SFTPError
			s.Err = errtext.Text(err)
			w.InvalidateLayout()
		})
		return
	}
	remoteDir := ""
	if c.sshMgr != nil {
		remoteDir = c.sshMgr.Cwd(sessID)
	}
	if remoteDir == "" {
		if wd, err := mgr.GetWd(sessID); err == nil {
			remoteDir = wd
		}
	}
	if remoteDir == "" {
		remoteDir = "/"
	}
	// State reads/writes must stay on the UI thread. On reopen the
	// pane keeps the directory the user last browsed; only a fresh
	// panel (RemoteDir empty) seeds from the session cwd.
	w.QueueCommand(func(w *gui.Window) {
		st := gui.State[State](w)
		if s := st.SFTP[sessID]; s != nil && s.RemoteDir != "" {
			remoteDir = s.RemoteDir
		}
		c.refreshRemote(w, sessID, remoteDir)
		c.refreshLocal(w, sessID, "")
		c.refreshTransfers(w, sessID)
	})
}

// initialLocalDir seeds the local pane from persisted state or home.
func (c *Controller) initialLocalDir() string {
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store != nil {
		if d := store.LastSftpLocalDir(); d != "" {
			return d
		}
	}
	return ""
}

// lastDialogDir returns the remembered file-dialog directory, if any.
func (c *Controller) lastDialogDir() string {
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store == nil {
		return ""
	}
	return store.LastDialogDir()
}

// rememberDialogPath persists the directory of a picked dialog path.
func (c *Controller) rememberDialogPath(selected string) {
	c.mu.Lock()
	store := c.store
	c.mu.Unlock()
	if store != nil {
		store.RememberDialogPath(selected)
	}
}

// --- pane refresh ---

// refreshRemote lists a remote dir on a goroutine and merges the
// result into panel state on the UI thread.
func (c *Controller) refreshRemote(w *gui.Window, sessID, dir string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	s.RemoteSeq++
	seq := s.RemoteSeq
	s.RemoteNav = dir
	showHidden := s.RemoteShowHidden
	go func() {
		files, err := mgr.ListFiles(sessID, dir, showHidden)
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			s := st.SFTP[sessID]
			if s == nil || s.RemoteSeq != seq {
				return
			}
			s.RemoteNav = ""
			if err != nil {
				if s.Status == SFTPLoading {
					s.Status = SFTPError
				}
				c.toast(gui.ToastError, "", errtext.Text(err))
				w.InvalidateLayout()
				return
			}
			sortRemoteEntries(files)
			s.RemoteEntries = files
			s.RemoteDir = dir
			s.RemoteInput = dir
			s.PruneRemoteSelection()
			if s.Status == SFTPLoading {
				s.Status = SFTPReady
				s.RemoteReady = true
			}
			w.InvalidateLayout()
		})
	}()
}

// refreshLocal lists a local dir on a goroutine.
func (c *Controller) refreshLocal(w *gui.Window, sessID, dir string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	dir = localListDir(s.LocalDir, dir)
	s.LocalSeq++
	seq := s.LocalSeq
	s.LocalNav = dir
	showHidden := s.LocalShowHidden
	go func() {
		listing, err := localfs.List(dir, showHidden)
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			s := st.SFTP[sessID]
			if s == nil || s.LocalSeq != seq {
				return
			}
			s.LocalNav = ""
			if err != nil {
				c.toast(gui.ToastError, "", errtext.Text(err))
				w.InvalidateLayout()
				return
			}
			s.LocalDir = listing.Dir
			s.LocalParent = listing.Parent
			s.LocalAtRoot = listing.AtRoot
			s.LocalEntries = listing.Entries
			s.LocalInput = listing.Dir
			s.PruneLocalSelection()
			c.mu.Lock()
			store := c.store
			c.mu.Unlock()
			if store != nil {
				if err := store.SetLastSftpLocalDir(listing.Dir); err != nil {
					c.logger.Warn("persist sftp local dir failed", zap.Error(err))
				}
			}
			w.InvalidateLayout()
		})
	}()
}

// localListDir resolves the directory a local refresh will list. An empty
// pane dir means home, matching localfs.List's own fallback; resolving it
// here keeps the LocalNav marker non-empty while that listing runs, so
// the pane still shows its loading overlay.
func localListDir(paneDir, dir string) string {
	if dir == "" {
		dir = paneDir
	}
	if dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return ""
}

// navigateRemote moves the remote pane to dir.
func (c *Controller) navigateRemote(w *gui.Window, sessID, dir string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || s.RemoteNav != "" || dir == "" {
		return
	}
	c.refreshRemote(w, sessID, dir)
}

// navigateLocal moves the local pane to dir.
func (c *Controller) navigateLocal(w *gui.Window, sessID, dir string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || s.LocalNav != "" || dir == "" {
		return
	}
	c.refreshLocal(w, sessID, dir)
}

// SFTPGoUpRemote / Local step to the parent directory.
func (c *Controller) SFTPGoUpRemote(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || s.RemoteDir == "" || s.RemoteDir == "/" {
		return
	}
	c.navigateRemote(w, sessID, remoteParent(s.RemoteDir))
}

func (c *Controller) SFTPGoUpLocal(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || s.LocalDir == "" || s.LocalAtRoot {
		return
	}
	c.navigateLocal(w, sessID, s.LocalParent)
}

// SFTPGoToRemote / Local navigate to the path typed in the bar.
func (c *Controller) SFTPGoToRemote(w *gui.Window, sessID, dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	if !strings.HasPrefix(dir, "/") {
		dir = "/" + dir
	}
	c.navigateRemote(w, sessID, pathCleanRemote(dir))
}

func (c *Controller) SFTPGoToLocal(w *gui.Window, sessID, dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	if !filepath.IsAbs(dir) {
		home, herr := os.UserHomeDir()
		switch {
		case herr == nil && dir == "~":
			dir = home
		case herr == nil && strings.HasPrefix(dir, "~/"):
			dir = filepath.Join(home, dir[2:])
		default:
			dir = filepath.Join(c.localDirFor(sessID), dir)
		}
	}
	c.navigateLocal(w, sessID, filepath.Clean(dir))
}

// localDirFor returns the pane's current local dir ("" if none).
func (c *Controller) localDirFor(sessID string) string {
	w := c.Window()
	if w == nil {
		return ""
	}
	st := gui.State[State](w)
	if s := st.SFTP[sessID]; s != nil {
		return s.LocalDir
	}
	return ""
}

// SFTPOpenRemoteDir opens a remote subdirectory by name.
func (c *Controller) SFTPOpenRemoteDir(w *gui.Window, sessID, name string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || s.RemoteDir == "" {
		return
	}
	c.navigateRemote(w, sessID, remoteJoin(s.RemoteDir, name))
}

// SFTPOpenLocalDir opens a local subdirectory by path.
func (c *Controller) SFTPOpenLocalDir(w *gui.Window, sessID, dir string) {
	c.navigateLocal(w, sessID, dir)
}

// SFTPRefresh* re-lists the pane in place.
func (c *Controller) SFTPRefreshRemote(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || s.RemoteDir == "" {
		return
	}
	c.refreshRemote(w, sessID, s.RemoteDir)
}

func (c *Controller) SFTPRefreshLocal(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	c.refreshLocal(w, sessID, s.LocalDir)
}

// SFTPToggleHidden flips the dotfile filter and refreshes.
func (c *Controller) SFTPToggleHiddenRemote(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	s.RemoteShowHidden = !s.RemoteShowHidden
	if s.RemoteDir != "" {
		c.refreshRemote(w, sessID, s.RemoteDir)
	}
}

func (c *Controller) SFTPToggleHiddenLocal(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	s.LocalShowHidden = !s.LocalShowHidden
	c.refreshLocal(w, sessID, s.LocalDir)
}

// SFTPToggleLocalPane collapses or expands the local file pane. When
// collapsed the shell shows the remote pane beside the terminal; when
// expanded SFTP stacks over the stage again. Expanding fades the local
// pane in; collapsing fades it out first and flips the layout once the
// fade lands, so the pane never blinks away. Focus follows the mode.
func (c *Controller) SFTPToggleLocalPane(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	switch {
	case s.LocalCollapsing:
		// A second click mid-fade cancels the collapse and fades back
		// from the opacity the pane already has, so cancelling does not
		// blink.
		c.fadeInSFTPLocalPane(w, sessID, s.LocalFade)
	case s.LocalCollapsed:
		s.LocalCollapsed = false
		c.fadeInSFTPLocalPane(w, sessID, 0)
		c.placeSFTPFocus(w, st, sessID)
	default:
		c.fadeOutSFTPLocalPane(w, sessID)
	}
}

// fadeInSFTPLocalPane fades the local pane (and the transfer column) in
// from the current opacity, so the dual-pane layout does not pop in fully
// drawn.
func (c *Controller) fadeInSFTPLocalPane(w *gui.Window, sessID string, from float32) {
	s := gui.State[State](w).SFTP[sessID]
	if s == nil {
		return
	}
	s.LocalCollapsing = false
	s.LocalFade = from
	tweenSFTPOpacity(w, sftpLocalFadeAnimID(sessID), from, 1, setSFTPLocalFade(sessID), nil)
}

// fadeOutSFTPLocalPane fades the local pane out and collapses it once
// the fade lands, mirroring the expand fade instead of a hard unmount.
func (c *Controller) fadeOutSFTPLocalPane(w *gui.Window, sessID string) {
	s := gui.State[State](w).SFTP[sessID]
	if s == nil {
		return
	}
	s.LocalCollapsing = true
	tweenSFTPOpacity(w, sftpLocalFadeAnimID(sessID), s.LocalFade, 0, setSFTPLocalFade(sessID), func(win *gui.Window) {
		st := gui.State[State](win)
		ss := st.SFTP[sessID]
		if ss == nil {
			return
		}
		ss.settleLocalCollapse()
		// Focus follows only while the panel still owns it: a close
		// during the fade already parked it where the user asked.
		if tab := st.TabBySessID(sessID); tab != nil && tab.SFTPOpen {
			c.placeSFTPFocus(win, st, sessID)
		}
	})
}

// setSFTPLocalFade is the tween writer of the local pane opacity; one
// writer keeps both fade directions in step.
func setSFTPLocalFade(sessID string) func(float32, *gui.Window) {
	return func(v float32, win *gui.Window) {
		if ss := gui.State[State](win).SFTP[sessID]; ss != nil {
			ss.LocalFade = v
		}
	}
}

// refreshAfterTransfer reloads both panes once a transfer ends.
func (c *Controller) refreshAfterTransfer(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	tab := st.TabBySessID(sessID)
	if tab == nil || !tab.SFTPOpen {
		return
	}
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	if s.RemoteDir != "" {
		c.refreshRemote(w, sessID, s.RemoteDir)
	}
	c.refreshLocal(w, sessID, s.LocalDir)
}

// refreshRemoteAfterEdit reloads the remote pane after an edit upload.
func (c *Controller) refreshRemoteAfterEdit(sessID string) {
	w := c.Window()
	if w == nil {
		return
	}
	w.QueueCommand(func(w *gui.Window) {
		st := gui.State[State](w)
		s := st.SFTP[sessID]
		if s == nil || s.RemoteDir == "" {
			return
		}
		c.refreshRemote(w, sessID, s.RemoteDir)
	})
}

// beginPaneBusy claims one pane's busy overlay for label. When the pane
// already has an operation in flight it reports false and leaves that
// operation's label alone, so overlapping operations cannot clear each
// other's overlay. UI thread only.
func (c *Controller) beginPaneBusy(w *gui.Window, sessID string, remote bool, label string) bool {
	s := gui.State[State](w).SFTP[sessID]
	if s == nil {
		return false
	}
	cur := &s.LocalBusy
	if remote {
		cur = &s.RemoteBusy
	}
	if *cur != "" {
		c.toast(gui.ToastInfo, "", i18n.T("sftp.please_wait"))
		return false
	}
	*cur = label
	return true
}

// clearPaneBusy releases the pane's busy overlay set by beginPaneBusy.
// UI thread only.
func (c *Controller) clearPaneBusy(w *gui.Window, sessID string, remote bool) {
	s := gui.State[State](w).SFTP[sessID]
	if s == nil {
		return
	}
	if remote {
		s.RemoteBusy = ""
		return
	}
	s.LocalBusy = ""
}

// --- transfers ---

// transfersBusy reports whether a pane navigation is in flight.
func transfersBusy(s *SFTPState) bool {
	return s.LocalNav != "" || s.RemoteNav != ""
}

// SFTPUploadSelected uploads the local pane's selection to the remote
// pane's current directory.
func (c *Controller) SFTPUploadSelected(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	paths := s.LocalPaths()
	if len(paths) == 0 {
		return
	}
	c.SFTPUploadLocalPaths(w, sessID, paths)
}

// SFTPDownloadSelected downloads the remote pane's selection into the
// local pane's current directory.
func (c *Controller) SFTPDownloadSelected(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil {
		return
	}
	paths := s.RemotePaths()
	if len(paths) == 0 {
		return
	}
	c.SFTPDownloadRemotePaths(w, sessID, paths)
}

// SFTPUploadLocalPaths enqueues uploads of local paths into the remote
// pane dir, prompting on conflicts.
func (c *Controller) SFTPUploadLocalPaths(w *gui.Window, sessID string, localPaths []string) {
	mgr := c.SFTPManager()
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if mgr == nil || s == nil || len(localPaths) == 0 {
		return
	}
	if transfersBusy(s) {
		c.toast(gui.ToastInfo, "", i18n.T("sftp.please_wait"))
		return
	}
	remoteDir := s.RemoteDir
	if remoteDir == "" {
		remoteDir = "/"
	}
	if !c.beginPaneBusy(w, sessID, true, i18n.T("sftp.busy_check")) {
		return
	}
	go func() {
		conflicts, err := mgr.UploadConflicts(sessID, remoteDir, localPaths)
		w.QueueCommand(func(w *gui.Window) {
			c.clearPaneBusy(w, sessID, true)
			w.InvalidateLayout()
			st := gui.State[State](w)
			s := st.SFTP[sessID]
			if s == nil {
				return
			}
			if err != nil {
				c.toast(gui.ToastError, "", errtext.Text(err))
				return
			}
			if len(conflicts) > 0 {
				w.Dialog(gui.DialogCfg{
					DialogType:    gui.DialogConfirm,
					Title:         i18n.T("sftp.confirm_overwrite_title"),
					Body:          overwritePrompt(conflicts),
					DefaultButton: gui.DialogButtonNo,
					OnOkYes: func(w *gui.Window) {
						c.enqueueUpload(w, sessID, localPaths, remoteDir)
					},
				})
				return
			}
			c.enqueueUpload(w, sessID, localPaths, remoteDir)
		})
	}()
}

func (c *Controller) enqueueUpload(w *gui.Window, sessID string, localPaths []string, remoteDir string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	paths := append([]string(nil), localPaths...)
	go func() {
		if err := mgr.UploadPaths(sessID, remoteDir, paths); err != nil {
			w.QueueCommand(func(w *gui.Window) {
				c.toast(gui.ToastError, "", errtext.Text(err))
			})
		}
	}()
}

// SFTPDownloadRemotePaths enqueues downloads of remote paths into the
// local pane dir, prompting on conflicts.
func (c *Controller) SFTPDownloadRemotePaths(w *gui.Window, sessID string, remotePaths []string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || len(remotePaths) == 0 {
		return
	}
	localDir := s.LocalDir
	if localDir == "" {
		localDir = c.initialLocalDir()
	}
	c.downloadRemotePathsTo(w, sessID, remotePaths, localDir)
}

// SFTPDownloadRemotePathsDialog asks for a target folder, then downloads
// the remote paths there. The transfer column keeps using the local pane
// dir via SFTPDownloadRemotePaths.
func (c *Controller) SFTPDownloadRemotePathsDialog(w *gui.Window, sessID string, remotePaths []string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if s == nil || len(remotePaths) == 0 {
		return
	}
	startDir := s.LocalDir
	if startDir == "" {
		startDir = c.lastDialogDir()
	}
	paths := append([]string(nil), remotePaths...)
	w.InWindowFolderDialog(gui.NativeFolderDialogCfg{
		Title:    i18n.T("sftp.choose_save_dir"),
		StartDir: startDir,
		OnDone: func(res gui.NativeDialogResult, w *gui.Window) {
			dirs := res.PathStrings()
			if res.Status != gui.DialogOK || len(dirs) == 0 {
				return
			}
			c.rememberDialogPath(dirs[0])
			c.downloadRemotePathsTo(w, sessID, paths, dirs[0])
		},
	})
}

// downloadRemotePathsTo enqueues downloads of remote paths into an
// explicit local dir, prompting on conflicts.
func (c *Controller) downloadRemotePathsTo(w *gui.Window, sessID string, remotePaths []string, localDir string) {
	mgr := c.SFTPManager()
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if mgr == nil || s == nil || len(remotePaths) == 0 {
		return
	}
	if transfersBusy(s) {
		c.toast(gui.ToastInfo, "", i18n.T("sftp.please_wait"))
		return
	}
	if !c.beginPaneBusy(w, sessID, false, i18n.T("sftp.busy_check")) {
		return
	}
	go func() {
		conflicts, err := mgr.DownloadConflicts(sessID, localDir, remotePaths)
		w.QueueCommand(func(w *gui.Window) {
			c.clearPaneBusy(w, sessID, false)
			w.InvalidateLayout()
			st := gui.State[State](w)
			s := st.SFTP[sessID]
			if s == nil {
				return
			}
			if err != nil {
				c.toast(gui.ToastError, "", errtext.Text(err))
				return
			}
			if len(conflicts) > 0 {
				w.Dialog(gui.DialogCfg{
					DialogType:    gui.DialogConfirm,
					Title:         i18n.T("sftp.confirm_overwrite_title"),
					Body:          overwritePrompt(conflicts),
					DefaultButton: gui.DialogButtonNo,
					OnOkYes: func(w *gui.Window) {
						c.enqueueDownload(w, sessID, remotePaths, localDir)
					},
				})
				return
			}
			c.enqueueDownload(w, sessID, remotePaths, localDir)
		})
	}()
}

func (c *Controller) enqueueDownload(w *gui.Window, sessID string, remotePaths []string, localDir string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	paths := append([]string(nil), remotePaths...)
	go func() {
		if err := mgr.DownloadPaths(sessID, localDir, paths); err != nil {
			w.QueueCommand(func(w *gui.Window) {
				c.toast(gui.ToastError, "", errtext.Text(err))
			})
		}
	}()
}

// --- in-window pickers ---

// SFTPUploadFileDialog opens the in-window file browser for upload sources.
func (c *Controller) SFTPUploadFileDialog(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	startDir := ""
	if s != nil {
		startDir = s.LocalDir
	}
	if startDir == "" {
		startDir = c.lastDialogDir()
	}
	w.InWindowOpenDialog(gui.NativeOpenDialogCfg{
		Title:         i18n.T("sftp.upload_file"),
		StartDir:      startDir,
		AllowMultiple: true,
		OnDone: func(res gui.NativeDialogResult, w *gui.Window) {
			if res.Status != gui.DialogOK || len(res.PathStrings()) == 0 {
				return
			}
			c.rememberDialogPath(res.PathStrings()[0])
			c.SFTPUploadLocalPaths(w, sessID, res.PathStrings())
		},
	})
}

// SFTPUploadFolderDialog opens the in-window folder browser for upload.
func (c *Controller) SFTPUploadFolderDialog(w *gui.Window, sessID string) {
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	startDir := ""
	if s != nil {
		startDir = s.LocalDir
	}
	if startDir == "" {
		startDir = c.lastDialogDir()
	}
	w.InWindowFolderDialog(gui.NativeFolderDialogCfg{
		Title:    i18n.T("sftp.upload_folder"),
		StartDir: startDir,
		OnDone: func(res gui.NativeDialogResult, w *gui.Window) {
			paths := res.PathStrings()
			if res.Status != gui.DialogOK || len(paths) == 0 {
				return
			}
			c.rememberDialogPath(paths[0])
			c.SFTPUploadLocalPaths(w, sessID, paths)
		},
	})
}

// --- remote file operations ---

// SFTPDeleteRemote confirms then deletes remote paths.
func (c *Controller) SFTPDeleteRemote(w *gui.Window, sessID string, remotePaths []string) {
	mgr := c.SFTPManager()
	st := gui.State[State](w)
	s := st.SFTP[sessID]
	if mgr == nil || s == nil || len(remotePaths) == 0 {
		return
	}
	w.Dialog(gui.DialogCfg{
		DialogType:    gui.DialogConfirm,
		Title:         i18n.T("sftp.confirm_delete_title"),
		Body:          deletePrompt(remotePaths),
		DefaultButton: gui.DialogButtonNo,
		OnOkYes: func(w *gui.Window) {
			paths := append([]string(nil), remotePaths...)
			if !c.beginPaneBusy(w, sessID, true, i18n.T("sftp.busy_delete")) {
				return
			}
			go func() {
				err := mgr.DeleteFiles(sessID, paths)
				w.QueueCommand(func(w *gui.Window) {
					c.clearPaneBusy(w, sessID, true)
					if err != nil {
						c.toast(gui.ToastError, "", errtext.Text(err))
					}
					c.SFTPRefreshRemote(w, sessID)
					w.InvalidateLayout()
				})
			}()
		},
	})
}

// SFTPEditRemote opens a remote file in the OS editor with upload-on-save.
func (c *Controller) SFTPEditRemote(w *gui.Window, sessID, remotePath string) {
	go func() {
		if err := c.EditRemoteFile(sessID, remotePath); err != nil {
			w.QueueCommand(func(w *gui.Window) {
				c.toast(gui.ToastError, "", errtext.Text(err))
			})
		}
	}()
}

// SFTPOpenLocal opens a local path with the OS default handler.
func (c *Controller) SFTPOpenLocal(localPath string) {
	if err := system.OpenPath(localPath); err != nil {
		c.toast(gui.ToastError, "", errtext.Text(err))
	}
}

// SFTPStateFor returns the panel state for rendering.
func (c *Controller) SFTPStateFor(w *gui.Window, sessID string) *SFTPState {
	st := gui.State[State](w)
	return st.SFTP[sessID]
}

// --- transfer list actions ---

// refreshTransfers merges persisted queue rows into the panel.
func (c *Controller) refreshTransfers(w *gui.Window, sessID string) {
	mgr := c.SFTPManager()
	st := gui.State[State](w)
	tab := st.TabBySessID(sessID)
	if mgr == nil || tab == nil {
		return
	}
	ownerKey := tab.OwnerKey
	if ownerKey == "" {
		ownerKey = c.sftpOwnerKey(reconnectReq{draft: tab.Draft})
	}
	go func() {
		pending, err := mgr.ListPendingTransfers(ownerKey)
		if err != nil {
			c.logger.Warn("list pending transfers failed", zap.Error(err))
			return
		}
		w.QueueCommand(func(w *gui.Window) {
			c.mu.Lock()
			// Merge: live rows win over persisted ones with the same ID.
			live := make(map[string]bool, len(c.transfers[sessID]))
			for _, p := range c.transfers[sessID] {
				live[p.ID] = true
			}
			for _, p := range pending {
				p.SessionID = sessID
				if !live[p.ID] {
					c.transfers[sessID] = transferUpsert(c.transfers[sessID], p)
				}
			}
			c.mu.Unlock()
			w.InvalidateLayout()
		})
	}()
}

// SFTPCancelTransfer cancels an active transfer.
func (c *Controller) SFTPCancelTransfer(w *gui.Window, sessID, id string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	go func() {
		if err := mgr.CancelTransfer(id); err != nil {
			w.QueueCommand(func(w *gui.Window) {
				c.toast(gui.ToastError, "", errtext.Text(err))
			})
		}
	}()
}

// SFTPRetryTransfer re-queues a failed/interrupted transfer.
func (c *Controller) SFTPRetryTransfer(w *gui.Window, sessID, id string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	go func() {
		if err := mgr.RetryTransfer(sessID, id); err != nil {
			w.QueueCommand(func(w *gui.Window) {
				c.toast(gui.ToastError, "", errtext.Text(err))
			})
		}
	}()
}

// SFTPDismissTransfer removes a finished transfer record.
func (c *Controller) SFTPDismissTransfer(w *gui.Window, sessID, id string) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	c.mu.Lock()
	c.transfers[sessID] = transferRemove(c.transfers[sessID], id)
	c.mu.Unlock()
	w.InvalidateLayout()
	go func() {
		if err := mgr.DismissTransfer(id); err != nil {
			c.logger.Warn("dismiss transfer failed", zap.String("id", id), zap.Error(err))
		}
	}()
}

// SFTPClearFinished removes completed/failed/cancelled/interrupted
// rows from the list and the queue.
func (c *Controller) SFTPClearFinished(w *gui.Window, sessID string, onlyFailed bool) {
	mgr := c.SFTPManager()
	if mgr == nil {
		return
	}
	c.mu.Lock()
	var ids []string
	kept := c.transfers[sessID][:0]
	for _, p := range c.transfers[sessID] {
		done := p.Done
		failed := p.Error != ""
		match := done && (!onlyFailed || failed)
		if match {
			ids = append(ids, p.ID)
			continue
		}
		kept = append(kept, p)
	}
	c.transfers[sessID] = kept
	c.mu.Unlock()
	w.InvalidateLayout()
	go func() {
		for _, id := range ids {
			if err := mgr.DismissTransfer(id); err != nil {
				c.logger.Warn("dismiss transfer failed", zap.String("id", id), zap.Error(err))
			}
		}
	}()
}

// --- session lifecycle ---

// closeSFTPSession tears down SFTP state for a dying session. When
// the SSH session is already dead there is nothing to upload to, so
// edits are discarded without prompting.
func (c *Controller) closeSFTPSession(sessID string) {
	c.DiscardSessionEdits(sessID)
	if mgr := c.SFTPManager(); mgr != nil {
		mgr.CloseSession(sessID)
	}
	go c.CleanupSessionEditDir(sessID)
}

// requestCloseSession runs after-func once unsaved remote edits are
// resolved: uploads them on Yes, discards on No.
func (c *Controller) requestCloseSession(w *gui.Window, sessID string, after func()) {
	if c.UnsavedEditCount(sessID) == 0 {
		after()
		return
	}
	w.Dialog(gui.DialogCfg{
		DialogType:    gui.DialogConfirm,
		Title:         i18n.T("dialog.edit_title"),
		Body:          i18n.T("sftp.confirm_upload_session"),
		DefaultButton: gui.DialogButtonNo,
		OnOkYes: func(w *gui.Window) {
			go func() {
				c.UploadSessionEdits(sessID)
				w.QueueCommand(func(w *gui.Window) { after() })
			}()
		},
		OnCancelNo: func(w *gui.Window) {
			c.DiscardSessionEdits(sessID)
			w.QueueCommand(func(w *gui.Window) { after() })
		},
	})
}

// CloseAllSFTP shuts down every SFTP client and edit watcher.
func (c *Controller) CloseAllSFTP() {
	c.CloseAllEdits()
	if mgr := c.SFTPManager(); mgr != nil {
		mgr.CloseAll()
	}
	c.CleanupAllEditDirs()
}

// --- helpers ---

func pathCleanRemote(p string) string {
	cleaned := path.Clean("/" + strings.TrimPrefix(p, "/"))
	if cleaned == "." || cleaned == "/" {
		return "/"
	}
	return cleaned
}

func pathBaseRemote(p string) string {
	return path.Base(strings.TrimSuffix(p, "/"))
}

func formatModeBits(bits uint32) string {
	if bits <= 0o777 {
		return fmt.Sprintf("%03o", bits)
	}
	return fmt.Sprintf("%04o", bits)
}

// parseID parses a required numeric id field (uid/gid).
func parseID(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil
}
