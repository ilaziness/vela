package app

import (
	"errors"
	"fmt"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/database"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/secret"
	"github.com/ilaziness/vela/internal/serial"
	"github.com/ilaziness/vela/internal/ssh"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/internal/usererr"
	"github.com/ilaziness/vela/ui/errtext"
	sshui "github.com/ilaziness/vela/ui/protocol/ssh"
)

// BookmarkDialDeps wires engines needed to test/connect bookmarks.
type BookmarkDialDeps struct {
	Bookmarks   *bookmark.Service
	SSH         *ssh.Manager
	Serial      *serial.Manager
	GlobalProxy func() ssh.GlobalProxy
	Vault       *secret.Vault
	Store       *config.Store
	DB          *database.Database
}

// SetBookmarkDial injects bookmark dial dependencies.
func (c *Controller) SetBookmarkDial(d BookmarkDialDeps) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bookmarks = d.Bookmarks
	c.sshMgr = d.SSH
	c.serialMgr = d.Serial
	c.globalProxy = d.GlobalProxy
	c.vault = d.Vault
	c.store = d.Store
	c.db = d.DB
	if c.globalProxy == nil {
		c.globalProxy = func() ssh.GlobalProxy { return ssh.GlobalProxy{} }
	}
}

// RegisterWindowPrompters binds SSH host-key and keyboard-interactive dialogs
// to w. It returns the context key that dials started from that window must
// pass to TestBookmark; release it with UnregisterWindowPrompters on close.
func (c *Controller) RegisterWindowPrompters(w *gui.Window) string {
	c.mu.Lock()
	mgr := c.sshMgr
	c.mu.Unlock()
	if mgr == nil {
		return ""
	}
	ctxKey := fmt.Sprintf("win-%d", w.PlatformID())
	mgr.RegisterWindowPrompters(ctxKey, sshui.NewHostKeyPrompter(w, mgr), sshui.NewKeyboardPrompter(w, mgr))
	return ctxKey
}

// UnregisterWindowPrompters releases prompters registered by RegisterWindowPrompters.
func (c *Controller) UnregisterWindowPrompters(ctxKey string) {
	if ctxKey == "" {
		return
	}
	c.mu.Lock()
	mgr := c.sshMgr
	c.mu.Unlock()
	mgr.UnregisterWindowPrompters(ctxKey)
}

// ReloadBookmarkGroups loads grouped bookmarks into window state.
// Call only from event handlers (open side panel / refresh), not from View build.
func (c *Controller) ReloadBookmarkGroups(w *gui.Window) {
	c.mu.Lock()
	svc := c.bookmarks
	logger := c.logger
	c.mu.Unlock()
	if svc == nil {
		return
	}
	groups, err := svc.ListGrouped()
	if err != nil {
		logger.Error("reload bookmark groups", zap.Error(err))
		w.Toast(gui.ToastCfg{
			Body:     i18n.Tf("bookmark.load_failed", errtext.Text(err)),
			Severity: gui.ToastError,
			Duration: 4 * time.Second,
		})
		return
	}
	gui.State[State](w).BookmarkGroups = groups
}

// TestBookmark dials using the form draft (PrepareTest restores masked secrets).
// It does not open a session tab. onDone runs on a background goroutine.
// ctxKey selects the window that owns host-key / keyboard dialogs; empty
// uses the main window.
func (c *Controller) TestBookmark(b bookmark.Bookmark, ctxKey string, onDone func(error)) {
	go func() {
		err := c.testBookmarkSync(b, ctxKey)
		if onDone != nil {
			onDone(err)
		}
	}()
}

// ConnectBookmark dials a bookmark into an idle tab when one exists,
// otherwise a new Connecting session tab. A second click while the
// first slot is already Connecting opens another tab, so parallel
// clicks still run side by side.
func (c *Controller) ConnectBookmark(w *gui.Window, id string) {
	if id == "" {
		return
	}
	target := c.openConnectingBookmarkTab(w, id)
	c.beginBookmarkConnect(w, target, id)
}

// openConnectingBookmarkTab lands a tree click in an idle tab (blank
// connect form or empty session pane) when one exists, otherwise
// appends a fresh single-pane session tab. The slot is Connecting
// immediately so the next click does not reuse it.
func (c *Controller) openConnectingBookmarkTab(w *gui.Window, id string) paneRef {
	st := gui.State[State](w)
	label, proto := c.lookupBookmarkMeta(w, id)
	pane := Pane{
		Status:     TabStatusConnecting,
		Label:      label,
		Protocol:   proto,
		BookmarkID: id,
	}
	if ref, ok := idleDialTarget(st); ok {
		if claimed, ok := c.claimIdleBookmark(w, ref, pane); ok {
			return claimed
		}
	}
	st.tabSeq++
	tabID := "tab-sess-" + itoa(st.tabSeq)
	tab := Tab{
		ID:         tabID,
		Kind:       TabSession,
		Layout:     LayoutSingle,
		ActivePane: 0,
		RatioMain:  0.5,
		RatioSub:   0.5,
		Panes:      []Pane{pane},
	}
	tab.SyncActive()
	st.Tabs = append(st.Tabs, tab)
	c.ActivateTab(w, tabID)
	return paneRef{tabID: tabID, pane: 0}
}

// claimIdleBookmark fills an idle slot and activates it. A connect form
// becomes a single-pane session tab so vault-cancel still drops a
// one-pane placeholder via RemoveTab.
func (c *Controller) claimIdleBookmark(w *gui.Window, ref paneRef, pane Pane) (paneRef, bool) {
	st := gui.State[State](w)
	tab := st.TabByID(ref.tabID)
	if tab == nil {
		return paneRef{}, false
	}
	if tab.Kind == TabConnect || ref.pane < 0 {
		*tab = Tab{
			ID:         tab.ID,
			Kind:       TabSession,
			Layout:     LayoutSingle,
			ActivePane: 0,
			RatioMain:  0.5,
			RatioSub:   0.5,
			Panes:      []Pane{pane},
		}
		tab.SyncActive()
		c.ActivateTab(w, tab.ID)
		return paneRef{tabID: tab.ID, pane: 0}, true
	}
	tab.EnsurePanes()
	idx := ref.pane
	if idx < 0 || idx >= len(tab.Panes) || !paneIsEmpty(tab.Panes[idx]) {
		return paneRef{}, false
	}
	tab.Panes[idx] = pane
	tab.ActivePane = idx
	tab.SyncActive()
	c.ActivateTab(w, tab.ID)
	return paneRef{tabID: tab.ID, pane: idx}, true
}

// lookupBookmarkMeta resolves a tab title and protocol for a bookmark
// without unlocking secrets. Prefers the in-memory groups list; falls
// back to a masked DB read.
func (c *Controller) lookupBookmarkMeta(w *gui.Window, id string) (string, termio.Protocol) {
	st := gui.State[State](w)
	for _, g := range st.BookmarkGroups {
		if g == nil {
			continue
		}
		for i := range g.Bookmarks {
			b := &g.Bookmarks[i]
			if b.ID != id {
				continue
			}
			proto, _ := termio.ParseProtocol(b.Protocol)
			return bookmarkTabLabel(b), proto
		}
	}
	c.mu.Lock()
	svc := c.bookmarks
	c.mu.Unlock()
	if svc == nil {
		return "", ""
	}
	b, err := svc.GetMasked(id)
	if err != nil || b == nil {
		return "", ""
	}
	proto, _ := termio.ParseProtocol(b.Protocol)
	return bookmarkTabLabel(b), proto
}

// beginBookmarkConnect is the shared vault gate + dial entry for
// bookmarks. target is the pane slot the session should land in (already
// Connecting for tree clicks and reconnect).
func (c *Controller) beginBookmarkConnect(w *gui.Window, target paneRef, id string) {
	if id == "" || target.tabID == "" {
		return
	}
	st := gui.State[State](w)
	c.mu.Lock()
	vault := c.vault
	store := c.store
	c.mu.Unlock()
	if vault == nil || store == nil {
		err := errors.New("bookmark dial is not configured")
		c.dialFailed(w, target, err, reconnectReq{bookmarkID: id})
		c.toastDialErr(w, target, err)
		return
	}
	markDialTarget(st, target)

	// Already unlocked: dial immediately without a dialog.
	if _, err := vault.Get(); err == nil {
		c.startBookmarkDial(w, target, id)
		return
	}

	key := dialKey(target)
	c.mu.Lock()
	if c.vaultWaiting == nil {
		c.vaultWaiting = make(map[string]string)
	}
	c.vaultWaiting[key] = id
	c.mu.Unlock()
	c.ensureVaultUnlockDialog(w, i18n.T("password.encrypt_decrypt_required"))
}

// finishVaultUnlock clears the unlock gate, starts waiting bookmark
// dials, then runs other queued jobs (AI send, cold resume).
func (c *Controller) finishVaultUnlock(w *gui.Window) {
	c.mu.Lock()
	waiting := c.vaultWaiting
	c.vaultWaiting = nil
	jobs := c.vaultJobs
	c.vaultJobs = nil
	c.vaultUnlocking = false
	c.mu.Unlock()
	for key, id := range waiting {
		tabID, paneIdx, ok := parsePaneKey(key)
		if !ok {
			continue
		}
		target := paneRef{tabID: tabID, pane: paneIdx}
		st := gui.State[State](w)
		tab := st.TabByID(tabID)
		if tab == nil {
			continue
		}
		tab.EnsurePanes()
		if paneIdx < 0 || paneIdx >= len(tab.Panes) {
			continue
		}
		if tab.Panes[paneIdx].Status != TabStatusConnecting {
			continue
		}
		c.startBookmarkDial(w, target, id)
	}
	runVaultJobs(w, jobs, true)
}

// cancelVaultUnlock drops every Connecting placeholder that was waiting
// on the unlock dialog. Reconnect panes (already had a reconnectReq) go
// back to Disconnected and keep their retry; first-connect tabs created
// by the tree are removed so cancel does not leave red stubs.
func (c *Controller) cancelVaultUnlock(w *gui.Window) {
	c.mu.Lock()
	waiting := c.vaultWaiting
	c.vaultWaiting = nil
	jobs := c.vaultJobs
	c.vaultJobs = nil
	c.vaultUnlocking = false
	c.mu.Unlock()
	st := gui.State[State](w)
	for key := range waiting {
		tabID, paneIdx, ok := parsePaneKey(key)
		if !ok {
			continue
		}
		tab := st.TabByID(tabID)
		if tab == nil {
			continue
		}
		tab.EnsurePanes()
		if paneIdx < 0 || paneIdx >= len(tab.Panes) {
			continue
		}
		p := tab.Panes[paneIdx]
		if p.Status != TabStatusConnecting || p.SessID != "" {
			continue
		}
		c.mu.Lock()
		_, hadReq := c.reconnect[key]
		if c.dialGen == nil {
			c.dialGen = make(map[string]uint64)
		}
		c.dialGen[key]++
		c.mu.Unlock()
		if hadReq {
			// Reconnect path: keep the tab and its retry request.
			tab.Panes[paneIdx].Status = TabStatusDisconnected
			tab.Panes[paneIdx].ConnErr = ""
			tab.SyncActive()
			continue
		}
		if len(tab.Panes) == 1 {
			st.RemoveTab(tabID)
			c.ensureConnectTab(st)
			continue
		}
		tab.Panes[paneIdx] = Pane{Status: TabStatusIdle}
		tab.SyncActive()
	}
	c.focusActiveTerm(st)
	runVaultJobs(w, jobs, false)
}

// startBookmarkDial runs the bookmark dial on a background goroutine
// and attaches or fails into the captured pane. gen guards against
// close-mid-dial races.
func (c *Controller) startBookmarkDial(w *gui.Window, target paneRef, id string) {
	key := dialKey(target)
	gen := c.beginDial(key)
	go c.runConnectBookmark(w, target, id, key, gen)
}

func (c *Controller) runConnectBookmark(w *gui.Window, target paneRef, id, key string, gen uint64) {
	sess, label, err := c.connectBookmarkSync(id)
	w.QueueCommand(func(win *gui.Window) {
		if !c.dialMatches(key, gen) {
			if sess != nil {
				_ = sess.Close()
				c.hub.Unregister(sess.ID())
			}
			return
		}
		req := reconnectReq{bookmarkID: id, label: label}
		if err != nil {
			c.dialFailed(win, target, err, req)
			c.toastDialErr(win, target, err)
			return
		}
		if err := c.attachSession(win, gui.State[State](win), sess, target, req); err != nil {
			c.dialFailed(win, target, err, req)
			c.toastDialErr(win, target, err)
			_ = sess.Close()
			c.hub.Unregister(sess.ID())
			return
		}
		win.Toast(gui.ToastCfg{
			Body:     i18n.Tf("shell.connect.connected", sess.Label()),
			Severity: gui.ToastSuccess,
			Duration: 3 * time.Second,
		})
	})
}

// connectBookmarkSync dials a saved bookmark. The second result is the
// tab title for that bookmark (name@user), empty when it has no name.
func (c *Controller) connectBookmarkSync(id string) (termio.Session, string, error) {
	c.mu.Lock()
	svc := c.bookmarks
	sshMgr := c.sshMgr
	serialMgr := c.serialMgr
	globalProxy := c.globalProxy
	hub := c.hub
	c.mu.Unlock()
	if svc == nil {
		return nil, "", errors.New("bookmark dial is not configured")
	}
	b, err := svc.GetMasked(id)
	if err != nil {
		return nil, "", err
	}
	label := bookmarkTabLabel(b)
	proto, ok := termio.ParseProtocol(b.Protocol)
	if !ok {
		return nil, "", usererr.Coded("session.unknown_protocol", "Unknown session protocol: %s", b.Protocol)
	}
	switch proto {
	case termio.ProtocolSSH:
		if sshMgr == nil || globalProxy == nil {
			return nil, "", errors.New("bookmark dial is not configured")
		}
		if err := bookmark.ValidateProxy(*b); err != nil {
			return nil, "", err
		}
		prep, err := svc.PrepareTest(*b)
		if err != nil {
			return nil, "", err
		}
		hops, err := svc.ResolveHops(prep.Endpoint, prep.JumpID)
		if err != nil {
			return nil, "", err
		}
		proxy, err := ssh.ResolveDialProxy(b.ProxyMode, ssh.ProxyConfig{
			Type: b.ProxyType, Host: b.ProxyHost, Port: b.ProxyPort,
			User: b.ProxyUser, Password: prep.ProxyPassword,
		}, globalProxy())
		if err != nil {
			return nil, "", ssh.MapUserError(err)
		}
		sessID, err := sshMgr.Connect(hops, proxy)
		if err != nil {
			return nil, "", ssh.MapUserError(err)
		}
		sess, err := sshMgr.GetSession(sessID)
		if err != nil {
			_ = sshMgr.CloseSession(sessID)
			return nil, "", ssh.MapUserError(err)
		}
		hs := ssh.AsTermio(sess)
		hub.Register(hs)
		return hs, label, nil
	case termio.ProtocolSerial:
		if serialMgr == nil {
			return nil, "", errors.New("bookmark dial is not configured")
		}
		sessID, err := serialMgr.Connect(serial.OpenConfig{
			Device:      b.SerialDevice,
			BaudRate:    b.BaudRate,
			DataBits:    b.DataBits,
			Parity:      b.Parity,
			StopBits:    b.StopBits,
			FlowControl: b.FlowControl,
			Charset:     b.Charset,
		})
		if err != nil {
			return nil, "", err
		}
		sess, err := serialMgr.GetSession(sessID)
		if err != nil {
			_ = serialMgr.CloseSession(sessID)
			return nil, "", err
		}
		hub.Register(sess)
		return sess, label, nil
	default:
		return nil, "", usererr.Coded("session.unknown_protocol", "Unknown session protocol: %s", b.Protocol)
	}
}

// bookmarkTabLabel is the tab title for a bookmark session: the saved
// name, plus the login user when the bookmark has one (serial entries
// have no user).
func bookmarkTabLabel(b *bookmark.Bookmark) string {
	if b.Title == "" {
		return ""
	}
	if b.User == "" {
		return b.Title
	}
	return b.Title + "@" + b.User
}

func (c *Controller) testBookmarkSync(b bookmark.Bookmark, ctxKey string) error {
	c.mu.Lock()
	svc := c.bookmarks
	sshMgr := c.sshMgr
	serialMgr := c.serialMgr
	globalProxy := c.globalProxy
	c.mu.Unlock()
	if svc == nil {
		return errors.New("bookmark dial is not configured")
	}

	proto, ok := termio.ParseProtocol(b.Protocol)
	if !ok {
		return usererr.Coded("session.unknown_protocol", "Unknown session protocol: %s", b.Protocol)
	}
	switch proto {
	case termio.ProtocolSSH:
		if sshMgr == nil || globalProxy == nil {
			return errors.New("bookmark dial is not configured")
		}
		if err := bookmark.ValidateProxy(b); err != nil {
			return err
		}
		prep, err := svc.PrepareTest(b)
		if err != nil {
			return err
		}
		hops, err := svc.ResolveHops(prep.Endpoint, prep.JumpID)
		if err != nil {
			return err
		}
		proxy, err := ssh.ResolveDialProxy(b.ProxyMode, ssh.ProxyConfig{
			Type: b.ProxyType, Host: b.ProxyHost, Port: b.ProxyPort,
			User: b.ProxyUser, Password: prep.ProxyPassword,
		}, globalProxy())
		if err != nil {
			return ssh.MapUserError(err)
		}
		return ssh.MapUserError(sshMgr.TestConnect(hops, proxy, ctxKey))
	case termio.ProtocolSerial:
		if serialMgr == nil {
			return errors.New("bookmark dial is not configured")
		}
		return serialMgr.TestConnect(serial.OpenConfig{
			Device:      b.SerialDevice,
			BaudRate:    b.BaudRate,
			DataBits:    b.DataBits,
			Parity:      b.Parity,
			StopBits:    b.StopBits,
			FlowControl: b.FlowControl,
			Charset:     b.Charset,
		})
	default:
		return usererr.Coded("session.unknown_protocol", "Unknown session protocol: %s", b.Protocol)
	}
}
