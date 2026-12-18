package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"
	cryptossh "golang.org/x/crypto/ssh"

	"github.com/ilaziness/vela/internal/docker"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/ssh"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/errtext"
)

const (
	dockerExecMaxOut    = 1 << 20 // 1 MiB
	dockerListTimeout   = 30 * time.Second
	dockerActionTimeout = 60 * time.Second
	dockerPullTimeout   = 3 * time.Minute
)

// DockerSnap is the per-session UI state for the container panel.
type DockerSnap struct {
	Runtime    docker.Runtime
	Available  []docker.Runtime // probed CLIs; length >1 shows a switcher
	Probed     bool
	Section    docker.PanelSection
	Filter     docker.ContainerFilter
	Query      string
	PullRef    string
	Containers []docker.Container
	Images     []docker.Image
	ExpandedID string
	Inspect    docker.Inspect
	HasInspect bool
	InspectErr string
	Busy       string // localized in-flight action, empty when idle
	Err        string
	inspectGen uint64 // drops a stale inspect that finishes after a newer one
}

func (s *DockerSnap) clone() DockerSnap {
	if s == nil {
		return DockerSnap{
			Section: docker.SectionContainers,
			Filter:  docker.FilterAll,
		}
	}
	out := *s
	if s.Available != nil {
		out.Available = append([]docker.Runtime(nil), s.Available...)
	}
	if s.Containers != nil {
		out.Containers = append([]docker.Container(nil), s.Containers...)
	}
	if s.Images != nil {
		out.Images = append([]docker.Image(nil), s.Images...)
	}
	return out
}

func (c *Controller) dockerSnap(sessID string) *DockerSnap {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.docker == nil {
		c.docker = make(map[string]*DockerSnap)
	}
	snap := c.docker[sessID]
	if snap == nil {
		snap = &DockerSnap{
			Section: docker.SectionContainers,
			Filter:  docker.FilterAll,
		}
		c.docker[sessID] = snap
	}
	return snap
}

// DockerSnapshot returns a copy of the session's container-panel state.
func (c *Controller) DockerSnapshot(sessID string) DockerSnap {
	if sessID == "" {
		return DockerSnap{Section: docker.SectionContainers, Filter: docker.FilterAll}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.docker == nil {
		return DockerSnap{Section: docker.SectionContainers, Filter: docker.FilterAll}
	}
	return c.docker[sessID].clone()
}

// SeedDockerSnapForTest installs panel state for headless UI tests.
func (c *Controller) SeedDockerSnapForTest(sessID string, snap DockerSnap) {
	if sessID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.docker == nil {
		c.docker = make(map[string]*DockerSnap)
	}
	cp := snap
	if cp.Section == "" {
		cp.Section = docker.SectionContainers
	}
	if cp.Filter == "" {
		cp.Filter = docker.FilterAll
	}
	c.docker[sessID] = &cp
}

// DropDocker discards container-panel state for a session.
func (c *Controller) DropDocker(sessID string) {
	if sessID == "" {
		return
	}
	c.mu.Lock()
	delete(c.docker, sessID)
	c.mu.Unlock()
}

// DropAllDocker discards every session's container-panel state (shutdown).
func (c *Controller) DropAllDocker() {
	c.mu.Lock()
	c.docker = nil
	c.mu.Unlock()
}

// SetDockerSection switches containers / images.
func (c *Controller) SetDockerSection(w *gui.Window, sessID string, section docker.PanelSection) {
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	snap.Section = section
	busy := snap.Busy != ""
	c.mu.Unlock()
	if !busy && section == docker.SectionImages {
		c.RefreshDocker(w, sessID)
	}
}

// SetDockerRuntime switches the active CLI when both docker and podman
// are available, then reloads lists for the new runtime.
func (c *Controller) SetDockerRuntime(w *gui.Window, sessID string, rt docker.Runtime) {
	if w == nil || sessID == "" || rt == docker.RuntimeNone {
		return
	}
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	if snap.Busy != "" || snap.Runtime == rt {
		c.mu.Unlock()
		return
	}
	ok := false
	for _, a := range snap.Available {
		if a == rt {
			ok = true
			break
		}
	}
	if !ok {
		c.mu.Unlock()
		return
	}
	snap.Runtime = rt
	snap.ExpandedID = ""
	snap.HasInspect = false
	snap.InspectErr = ""
	snap.Containers = nil
	snap.Images = nil
	snap.Err = ""
	c.mu.Unlock()
	c.RefreshDocker(w, sessID)
}

// SetDockerFilter updates the local container status filter.
func (c *Controller) SetDockerFilter(_ *gui.Window, sessID string, filter docker.ContainerFilter) {
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	snap.Filter = filter
	c.mu.Unlock()
}

// SetDockerQuery updates the local search string.
func (c *Controller) SetDockerQuery(_ *gui.Window, sessID, query string) {
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	snap.Query = query
	c.mu.Unlock()
}

// SetDockerPullRef keeps the pull field text across rebuilds.
func (c *Controller) SetDockerPullRef(_ *gui.Window, sessID, ref string) {
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	snap.PullRef = ref
	c.mu.Unlock()
}

// ToggleDockerExpand expands or collapses a container row and loads inspect.
func (c *Controller) ToggleDockerExpand(w *gui.Window, sessID, id string) {
	if sessID == "" || id == "" {
		return
	}
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	if snap.ExpandedID == id {
		snap.ExpandedID = ""
		snap.HasInspect = false
		snap.InspectErr = ""
		c.mu.Unlock()
		return
	}
	// Don't expand while another action is in flight — otherwise the
	// pane sits on "loading" with no inspect queued until collapse.
	if snap.Busy != "" || snap.Runtime == docker.RuntimeNone {
		c.mu.Unlock()
		return
	}
	snap.ExpandedID = id
	snap.HasInspect = false
	snap.InspectErr = ""
	c.mu.Unlock()
	c.loadDockerInspect(w, sessID, id)
}

// RefreshDocker probes the runtime (once) and reloads lists.
func (c *Controller) RefreshDocker(w *gui.Window, sessID string) {
	if sessID == "" || w == nil {
		return
	}
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	if snap.Busy != "" {
		c.mu.Unlock()
		return
	}
	snap.Busy = i18n.T("docker.busy.refresh")
	snap.Err = ""
	c.mu.Unlock()

	mgr := c.sshMgr
	logger := c.logger
	go func() {
		defer c.clearDockerBusy(w, sessID)
		if mgr == nil {
			c.setDockerErr(w, sessID, i18n.T("docker.err.unavailable"))
			return
		}
		c.mu.Lock()
		rt := snap.Runtime
		c.mu.Unlock()
		// Always re-probe on refresh so a failed or empty result is not sticky.
		out, err := mgr.Exec(context.Background(), sessID, docker.ProbeScript, dockerListTimeout, dockerExecMaxOut)
		if err != nil {
			logger.Warn("docker probe failed", zap.String("sess", sessID), zap.Error(err))
			c.setDockerErr(w, sessID, dockerExecErr(out, err))
			return
		}
		if err := docker.CheckTruncated(out); err != nil {
			c.setDockerErr(w, sessID, i18n.T("docker.err.truncated"))
			return
		}
		available := docker.ParseRuntimes(out)
		rt = docker.PreferRuntime(available, rt)
		c.mu.Lock()
		snap.Probed = true
		snap.Available = available
		snap.Runtime = rt
		c.mu.Unlock()
		if rt == docker.RuntimeNone {
			c.mu.Lock()
			snap.Containers = nil
			snap.Images = nil
			snap.Err = ""
			c.mu.Unlock()
			return
		}
		if err := c.reloadDockerLists(w, sessID, rt); err != nil {
			c.setDockerErr(w, sessID, errtext.Text(err))
		}
	}()
}

func (c *Controller) reloadDockerLists(w *gui.Window, sessID string, rt docker.Runtime) error {
	mgr := c.sshMgr
	psCmd, err := docker.CmdListContainers(rt)
	if err != nil {
		return err
	}
	out, err := mgr.Exec(context.Background(), sessID, psCmd, dockerListTimeout, dockerExecMaxOut)
	if err != nil {
		return errors.New(dockerExecErr(out, err))
	}
	containers, err := docker.ParseContainers(out)
	if err != nil {
		if errors.Is(err, docker.ErrTruncated) {
			return errors.New(i18n.T("docker.err.truncated"))
		}
		return err
	}
	imgCmd, err := docker.CmdListImages(rt)
	if err != nil {
		return err
	}
	imgOut, err := mgr.Exec(context.Background(), sessID, imgCmd, dockerListTimeout, dockerExecMaxOut)
	if err != nil {
		return errors.New(dockerExecErr(imgOut, err))
	}
	images, err := docker.ParseImages(imgOut)
	if err != nil {
		if errors.Is(err, docker.ErrTruncated) {
			return errors.New(i18n.T("docker.err.truncated"))
		}
		return err
	}
	w.QueueCommand(func(win *gui.Window) {
		if !c.dockerSessionAlive(win, sessID) {
			return
		}
		snap := c.dockerSnap(sessID)
		c.mu.Lock()
		snap.Containers = containers
		snap.Images = images
		snap.Err = ""
		reinspect := ""
		expanded := snap.ExpandedID
		if expanded != "" {
			found := false
			for _, ct := range containers {
				if ct.ID == expanded || strings.HasPrefix(ct.ID, expanded) || strings.HasPrefix(expanded, ct.ID) {
					found = true
					snap.ExpandedID = ct.ID
					snap.HasInspect = false
					snap.InspectErr = ""
					reinspect = ct.ID
					break
				}
			}
			if !found {
				snap.ExpandedID = ""
				snap.HasInspect = false
				snap.InspectErr = ""
			}
		}
		c.mu.Unlock()
		if reinspect != "" {
			c.loadDockerInspect(win, sessID, reinspect)
		}
	})
	return nil
}

func (c *Controller) loadDockerInspect(w *gui.Window, sessID, id string) {
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	rt := snap.Runtime
	snap.inspectGen++
	gen := snap.inspectGen
	c.mu.Unlock()
	if rt == docker.RuntimeNone {
		return
	}
	mgr := c.sshMgr
	// Inspect loading stays in the expand pane only — do not set Busy,
	// or the header swaps the refresh button for status text and the
	// panel jumps.
	go func() {
		cmd, err := docker.CmdInspect(rt, id)
		if err != nil {
			c.setDockerInspectErr(w, sessID, id, gen, errtext.Text(err))
			return
		}
		out, err := mgr.Exec(context.Background(), sessID, cmd, dockerListTimeout, dockerExecMaxOut)
		if err != nil {
			c.setDockerInspectErr(w, sessID, id, gen, dockerExecErr(out, err))
			return
		}
		ins, err := docker.ParseInspect(out)
		if err != nil {
			msg := errtext.Text(err)
			if errors.Is(err, docker.ErrTruncated) {
				msg = i18n.T("docker.err.truncated")
			}
			c.setDockerInspectErr(w, sessID, id, gen, msg)
			return
		}
		w.QueueCommand(func(win *gui.Window) {
			if !c.dockerSessionAlive(win, sessID) {
				return
			}
			snap := c.dockerSnap(sessID)
			c.mu.Lock()
			if snap.ExpandedID == id && snap.inspectGen == gen {
				snap.Inspect = ins
				snap.HasInspect = true
				snap.InspectErr = ""
			}
			c.mu.Unlock()
		})
	}()
}

// DockerStart / DockerStop / DockerRestart / DockerRemove act on a container id.
func (c *Controller) DockerStart(w *gui.Window, sessID, id string) {
	c.runDockerContainerAction(w, sessID, id, i18n.T("docker.busy.start"), docker.CmdStart)
}

func (c *Controller) DockerStop(w *gui.Window, sessID, id string) {
	c.runDockerContainerAction(w, sessID, id, i18n.T("docker.busy.stop"), docker.CmdStop)
}

func (c *Controller) DockerRestart(w *gui.Window, sessID, id string) {
	c.runDockerContainerAction(w, sessID, id, i18n.T("docker.busy.restart"), docker.CmdRestart)
}

func (c *Controller) DockerRemove(w *gui.Window, sessID, id, name string) {
	if w == nil || sessID == "" || id == "" {
		return
	}
	label := name
	if label == "" {
		label = id
	}
	w.Dialog(gui.DialogCfg{
		DialogType: gui.DialogConfirm,
		Title:      i18n.T("docker.confirm.remove_title"),
		Body:       i18n.Tf("docker.confirm.remove_body", label),
		OnOkYes: func(win *gui.Window) {
			c.runDockerContainerAction(win, sessID, id, i18n.T("docker.busy.remove"), docker.CmdRemove)
		},
	})
}

type dockerCmdFn func(docker.Runtime, string) (string, error)

func (c *Controller) runDockerContainerAction(w *gui.Window, sessID, id, busy string, build dockerCmdFn) {
	if w == nil || sessID == "" || id == "" {
		return
	}
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	if snap.Busy != "" || snap.Runtime == docker.RuntimeNone {
		c.mu.Unlock()
		return
	}
	rt := snap.Runtime
	snap.Busy = busy
	snap.Err = ""
	c.mu.Unlock()
	mgr := c.sshMgr
	go func() {
		defer c.clearDockerBusy(w, sessID)
		cmd, err := build(rt, id)
		if err != nil {
			c.setDockerErr(w, sessID, errtext.Text(err))
			return
		}
		out, err := mgr.Exec(context.Background(), sessID, cmd, dockerActionTimeout, dockerExecMaxOut)
		if err != nil {
			c.setDockerErr(w, sessID, dockerExecErr(out, err))
			return
		}
		if err := c.reloadDockerLists(w, sessID, rt); err != nil {
			c.setDockerErr(w, sessID, err.Error())
		}
	}()
}

// DockerPull pulls an image by reference.
func (c *Controller) DockerPull(w *gui.Window, sessID, ref string) {
	ref = strings.TrimSpace(ref)
	if w == nil || sessID == "" || ref == "" {
		return
	}
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	if snap.Busy != "" || snap.Runtime == docker.RuntimeNone {
		c.mu.Unlock()
		return
	}
	rt := snap.Runtime
	snap.Busy = i18n.Tf("docker.busy.pull", ref)
	snap.Err = ""
	c.mu.Unlock()
	mgr := c.sshMgr
	go func() {
		defer c.clearDockerBusy(w, sessID)
		cmd, err := docker.CmdPull(rt, ref)
		if err != nil {
			c.setDockerErr(w, sessID, errtext.Text(err))
			return
		}
		out, err := mgr.Exec(context.Background(), sessID, cmd, dockerPullTimeout, dockerExecMaxOut)
		if err != nil {
			msg := pullRemoteErr(out, err)
			c.setDockerErr(w, sessID, msg)
			w.QueueCommand(func(win *gui.Window) {
				win.Toast(gui.ToastCfg{
					Body:     msg,
					Severity: gui.ToastError,
					Duration: 5 * time.Second,
				})
			})
			return
		}
		if err := c.reloadDockerLists(w, sessID, rt); err != nil {
			c.setDockerErr(w, sessID, err.Error())
			return
		}
		w.QueueCommand(func(win *gui.Window) {
			if !c.dockerSessionAlive(win, sessID) {
				return
			}
			snap := c.dockerSnap(sessID)
			c.mu.Lock()
			snap.PullRef = ""
			c.mu.Unlock()
			win.Toast(gui.ToastCfg{
				Body:     i18n.Tf("docker.pull_ok", ref),
				Severity: gui.ToastSuccess,
				Duration: 3 * time.Second,
			})
		})
	}()
}

// DockerRmi removes one image after local confirm.
func (c *Controller) DockerRmi(w *gui.Window, sessID string, img docker.Image) {
	if w == nil || sessID == "" || img.ID == "" {
		return
	}
	ref := img.Ref()
	w.Dialog(gui.DialogCfg{
		DialogType: gui.DialogConfirm,
		Title:      i18n.T("docker.confirm.rmi_title"),
		Body:       i18n.Tf("docker.confirm.rmi_body", ref),
		OnOkYes: func(win *gui.Window) {
			c.runDockerImageAction(win, sessID, i18n.T("docker.busy.rmi"), func(rt docker.Runtime) (string, error) {
				return docker.CmdRmi(rt, ref)
			})
		},
	})
}

// DockerPruneImages removes dangling images after confirm.
func (c *Controller) DockerPruneImages(w *gui.Window, sessID string) {
	if w == nil || sessID == "" {
		return
	}
	w.Dialog(gui.DialogCfg{
		DialogType: gui.DialogConfirm,
		Title:      i18n.T("docker.confirm.prune_title"),
		Body:       i18n.T("docker.confirm.prune_body"),
		OnOkYes: func(win *gui.Window) {
			c.runDockerImageAction(win, sessID, i18n.T("docker.busy.prune"), docker.CmdImagePrune)
		},
	})
}

func (c *Controller) runDockerImageAction(w *gui.Window, sessID, busy string, build func(docker.Runtime) (string, error)) {
	snap := c.dockerSnap(sessID)
	c.mu.Lock()
	if snap.Busy != "" || snap.Runtime == docker.RuntimeNone {
		c.mu.Unlock()
		return
	}
	rt := snap.Runtime
	snap.Busy = busy
	snap.Err = ""
	c.mu.Unlock()
	mgr := c.sshMgr
	go func() {
		defer c.clearDockerBusy(w, sessID)
		cmd, err := build(rt)
		if err != nil {
			c.setDockerErr(w, sessID, errtext.Text(err))
			return
		}
		out, err := mgr.Exec(context.Background(), sessID, cmd, dockerActionTimeout, dockerExecMaxOut)
		if err != nil {
			c.setDockerErr(w, sessID, dockerExecErr(out, err))
			return
		}
		if err := c.reloadDockerLists(w, sessID, rt); err != nil {
			c.setDockerErr(w, sessID, err.Error())
		}
	}()
}

// DockerOpenLogs opens a new PTY tab following container logs.
func (c *Controller) DockerOpenLogs(w *gui.Window, sessID, id, name string) {
	c.openDockerPTY(w, sessID, id, name, true)
}

// DockerOpenShell opens a new PTY tab with an interactive shell in the container.
func (c *Controller) DockerOpenShell(w *gui.Window, sessID, id, name string) {
	c.openDockerPTY(w, sessID, id, name, false)
}

func (c *Controller) openDockerPTY(w *gui.Window, linkID, id, name string, logs bool) {
	if w == nil || linkID == "" || id == "" {
		return
	}
	snap := c.dockerSnap(linkID)
	c.mu.Lock()
	rt := snap.Runtime
	busy := snap.Busy != ""
	c.mu.Unlock()
	if busy || rt == docker.RuntimeNone {
		return
	}
	var (
		cmd string
		err error
	)
	if logs {
		cmd, err = docker.CmdLogsFollow(rt, id)
	} else {
		cmd, err = docker.CmdExecShell(rt, id)
	}
	if err != nil {
		w.Toast(gui.ToastCfg{Body: errtext.Text(err), Severity: gui.ToastError, Duration: 4 * time.Second})
		return
	}
	label := name
	if label == "" {
		label = id
	}
	if logs {
		label = i18n.Tf("docker.tab.logs", label)
	} else {
		label = i18n.Tf("docker.tab.exec", label)
	}

	st := gui.State[State](w)
	st.tabSeq++
	tabID := "tab-sess-" + itoa(st.tabSeq)
	pane := Pane{
		Status:   TabStatusConnecting,
		Label:    label,
		Protocol: termio.ProtocolSSH,
		ExecCmd:  cmd,
	}
	tab := Tab{
		ID:         tabID,
		Kind:       TabSession,
		Layout:     LayoutSingle,
		ActivePane: 0,
		RatioMain:  0.5,
		RatioSub:   0.5,
		Panes:      []Pane{pane},
		Title:      label,
	}
	tab.SyncActive()
	st.Tabs = append(st.Tabs, tab)
	c.ActivateTab(w, tabID)

	mgr := c.sshMgr
	hub := c.hub
	logger := c.logger
	go func() {
		sessID, err := mgr.OpenExec(linkID, cmd, label)
		w.QueueCommand(func(win *gui.Window) {
			st := gui.State[State](win)
			tab := st.TabByID(tabID)
			if tab == nil {
				if sessID != "" {
					_ = mgr.CloseSession(sessID)
				}
				return
			}
			if err != nil {
				logger.Warn("docker OpenExec failed", zap.Error(err))
				st.RemoveTab(tabID)
				c.ensureConnectTab(st)
				win.Toast(gui.ToastCfg{
					Body:     dockerExecErr("", err),
					Severity: gui.ToastError,
					Duration: 4 * time.Second,
				})
				return
			}
			sess, getErr := mgr.GetSession(sessID)
			if getErr != nil {
				st.RemoveTab(tabID)
				c.ensureConnectTab(st)
				_ = mgr.CloseSession(sessID)
				win.Toast(gui.ToastCfg{
					Body:     errtext.Text(getErr),
					Severity: gui.ToastError,
					Duration: 4 * time.Second,
				})
				return
			}
			hs := ssh.AsTermio(sess)
			hub.Register(hs)
			if attachErr := c.attachSession(win, st, hs, paneRef{tabID: tabID, pane: 0}, reconnectReq{label: label}); attachErr != nil {
				hub.Unregister(sessID)
				_ = mgr.CloseSession(sessID)
				st.RemoveTab(tabID)
				c.ensureConnectTab(st)
				win.Toast(gui.ToastCfg{
					Body:     errtext.Text(attachErr),
					Severity: gui.ToastError,
					Duration: 4 * time.Second,
				})
				return
			}
			if t := st.TabByID(tabID); t != nil && len(t.Panes) > 0 {
				t.Panes[0].ExecCmd = cmd
				t.Title = label
				t.SyncActive()
			}
		})
	}()
}

func (c *Controller) clearDockerBusy(w *gui.Window, sessID string) {
	if w == nil {
		return
	}
	w.QueueCommand(func(win *gui.Window) {
		if !c.dockerSessionAlive(win, sessID) {
			return
		}
		snap := c.dockerSnap(sessID)
		c.mu.Lock()
		snap.Busy = ""
		c.mu.Unlock()
	})
}

func (c *Controller) setDockerErr(w *gui.Window, sessID, msg string) {
	w.QueueCommand(func(win *gui.Window) {
		if !c.dockerSessionAlive(win, sessID) {
			return
		}
		snap := c.dockerSnap(sessID)
		c.mu.Lock()
		snap.Err = msg
		c.mu.Unlock()
	})
}

func (c *Controller) setDockerInspectErr(w *gui.Window, sessID, id string, gen uint64, msg string) {
	w.QueueCommand(func(win *gui.Window) {
		if !c.dockerSessionAlive(win, sessID) {
			return
		}
		snap := c.dockerSnap(sessID)
		c.mu.Lock()
		if snap.ExpandedID == id && snap.inspectGen == gen {
			snap.HasInspect = false
			snap.InspectErr = msg
		}
		c.mu.Unlock()
	})
}

func (c *Controller) dockerSessionAlive(w *gui.Window, sessID string) bool {
	st := gui.State[State](w)
	_, _, ok := st.PaneOf(sessID)
	return ok
}

// markExecEnded keeps Term scrollback when a PTY-exec process exits.
// Returns true when the pane was an exec session and was handled.
func (c *Controller) markExecEnded(w *gui.Window, sessID string) bool {
	st := gui.State[State](w)
	tabID, idx, ok := st.PaneOf(sessID)
	if !ok {
		return false
	}
	tab := st.TabByID(tabID)
	if tab == nil || idx >= len(tab.Panes) {
		return false
	}
	p := &tab.Panes[idx]
	if p.ExecCmd == "" {
		return false
	}
	p.ExecEnded = true
	tab.SyncActive()
	return true
}

// pullRemoteErr picks the daemon's error out of pull output. Progress
// lines are rewritten with CR, so the raw last line is usually a
// download bar rather than "manifest unknown" / "access denied".
func pullRemoteErr(out string, err error) string {
	flat := strings.ReplaceAll(out, "\r", "\n")
	var last, hit string
	for _, line := range strings.Split(flat, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "…[truncated]" {
			continue
		}
		last = line
		low := strings.ToLower(line)
		// Keep the last error-like line. Bare "unknown" also appears in
		// progress, so only match an actual error/denied sentence.
		if strings.Contains(low, "error") ||
			strings.Contains(low, "denied") ||
			strings.Contains(low, "unauthorized") {
			hit = line
		}
	}
	if hit != "" {
		return clipLine(hit)
	}
	if last != "" {
		return clipLine(last)
	}
	return dockerExecErr(out, err)
}

func clipLine(s string) string {
	const max = 240
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func dockerExecErr(out string, err error) string {
	detail := strings.TrimSpace(out)
	if detail != "" {
		// Prefer the last non-empty line of CombinedOutput.
		lines := strings.Split(detail, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			line := strings.TrimSpace(lines[i])
			if line != "" && line != "…[truncated]" {
				detail = line
				break
			}
		}
		return detail
	}
	var exitErr *cryptossh.ExitError
	if errors.As(err, &exitErr) {
		return errtext.Text(err)
	}
	return errtext.Text(ssh.MapUserError(err))
}
