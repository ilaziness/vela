package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-term/term"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	agentmodel "github.com/ilaziness/vela/ui/agent/model"
	"github.com/ilaziness/vela/ui/errtext"
)

// SetAgent injects the agent service during bootstrap.
func (c *Controller) SetAgent(s *agent.Service) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.agent = s
}

// AgentReloadConfig hot-swaps the engine after settings save AI config.
func (c *Controller) AgentReloadConfig() {
	if w := c.Window(); w != nil {
		w.QueueCommand(func(win *gui.Window) {
			c.syncAgentProviderSelection(gui.State[State](win))
		})
	}
	svc := c.agentService()
	if svc == nil {
		return
	}
	go func() {
		if err := svc.Reload(); err != nil {
			c.logger.Warn("agent reload config", zap.Error(err))
		}
	}()
}

// AgentServiceReady reports whether the agent backend is wired, AI is
// enabled in settings, and at least one provider is configured.
func (c *Controller) AgentServiceReady() bool {
	svc := c.agentService()
	if svc == nil {
		return false
	}
	cfg, err := svc.GetConfig()
	return err == nil && cfg != nil && cfg.Enabled && len(cfg.Providers) > 0
}

// AgentProviderOptions returns dropdown options for the sidebar model selector.
func (c *Controller) AgentProviderOptions() []gui.SelectOption {
	svc := c.agentService()
	if svc == nil {
		return nil
	}
	cfg, err := svc.GetConfig()
	if err != nil || cfg == nil || len(cfg.Providers) == 0 {
		return nil
	}
	opts := make([]gui.SelectOption, 0, len(cfg.Providers))
	for _, p := range cfg.Providers {
		model := strings.TrimSpace(p.Model)
		if model == "" {
			model = string(p.Provider)
		}
		label := model + " · " + ai.ProviderLabel(p.Provider)
		opts = append(opts, gui.SelectOption{Label: label, Value: p.ID})
	}
	return opts
}

func (c *Controller) syncAgentProviderSelection(st *State) {
	if st == nil || c == nil {
		return
	}
	svc := c.agentService()
	if svc == nil {
		return
	}
	cfg, err := svc.GetConfig()
	if err != nil || cfg == nil || len(cfg.Providers) == 0 {
		st.AgentSelectedProviderID = ""
		return
	}
	want := strings.TrimSpace(st.AgentSelectedProviderID)
	if want == "" && c.store != nil {
		want = c.store.AgentProviderID()
	}
	if p, ok := cfg.ProviderByID(want); ok {
		st.AgentSelectedProviderID = p.ID
		return
	}
	first := cfg.Providers[0].ID
	st.AgentSelectedProviderID = first
	if c.store != nil {
		if err := c.store.SetAgentProviderID(first); err != nil && c.logger != nil {
			c.logger.Warn("persist default agent provider", zap.Error(err))
		}
	}
}

// AgentSetProvider selects the active AI provider/model and persists it.
func (c *Controller) AgentSetProvider(w *gui.Window, providerID string) {
	if c == nil || w == nil {
		return
	}
	st := gui.State[State](w)
	providerID = strings.TrimSpace(providerID)
	if providerID == "" || st.AgentSelectedProviderID == providerID {
		return
	}
	st.AgentSelectedProviderID = providerID
	if c.store != nil {
		if err := c.store.SetAgentProviderID(providerID); err != nil && c.logger != nil {
			c.logger.Warn("persist agent provider", zap.Error(err))
		}
	}
}

func (c *Controller) agentService() *agent.Service {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.agent
}

// AgentEmit receives every service stream chunk on a Run goroutine and folds
// it into the live transcript on the UI thread.
func (c *Controller) AgentEmit(chunk agent.AIStreamChunkData) {
	w := c.Window()
	if w == nil {
		return
	}
	w.QueueCommand(func(w *gui.Window) {
		st := gui.State[State](w)
		if chunk.Type == ai.EventSessionTitle {
			c.applySessionTitle(st, chunk.SessionID, chunk.Title)
			return
		}
		if st.AgentChat == nil || st.AgentChat.SessionID != chunk.SessionID {
			return
		}
		st.AgentChat.Apply(chunk)
	})
}

// applySessionTitle updates the history list always, and the open chat header
// when that session is selected. Must not go through Chat.Apply.
func (c *Controller) applySessionTitle(st *State, sessionID, title string) {
	if sessionID == "" || title == "" {
		return
	}
	for _, sess := range st.AgentSessions {
		if sess != nil && sess.ID == sessionID {
			sess.Title = title
			break
		}
	}
	if st.AgentChat != nil && st.AgentChat.SessionID == sessionID {
		st.AgentChat.SessionTitle = title
	}
}

// AgentSlideAnimID names the tween that slides the assistant dock open
// and closed by moving its splitter ratio.
const AgentSlideAnimID = "agent-dock-slide"

// AgentDefaultRatio is the first-pane share the dock opens at when the
// divider has never been dragged (~30% of the stage for the assistant).
const AgentDefaultRatio float32 = 0.70

// ClampAgentRatio keeps the assistant usable: the first pane keeps at
// least 40% and the dock at most 5% of the split.
func ClampAgentRatio(r float32) float32 {
	if r < 0.4 {
		return 0.4
	}
	if r > 0.95 {
		return 0.95
	}
	return r
}

// AgentSplitRatio is the first-pane share to render. AgentRatio holds
// the live value (the slide writes it every frame); AgentDockRatio is
// the user's remembered drag target. A stored drag is clamped on write,
// and a slide passes its raw value through so the dock can reach the
// fully collapsed edge (ratio 1) mid-animation.
func AgentSplitRatio(st *State) float32 {
	if st.AgentRatio > 0 {
		if st.AgentRatio > 1 {
			return 1
		}
		return st.AgentRatio
	}
	if st.AgentDockRatio > 0 {
		return ClampAgentRatio(st.AgentDockRatio)
	}
	return AgentDefaultRatio
}

// AgentRestRatio is the share the dock settles at when open: the user's
// remembered drag, or the default.
func AgentRestRatio(st *State) float32 {
	if st.AgentDockRatio > 0 {
		return ClampAgentRatio(st.AgentDockRatio)
	}
	return AgentDefaultRatio
}

// AgentClosing reports whether the dock is mid-close: the panel is no
// longer open but its slide is still running. The shell renders the
// splitter uncollapsed at the animated ratio while this holds, so the
// slide is visible instead of snapping shut.
func AgentClosing(w *gui.Window) bool {
	if gui.State[State](w).AgentOpen {
		return false
	}
	return w.HasAnimation(AgentSlideAnimID)
}

// AgentToggle opens or closes the assistant side panel.
func (c *Controller) AgentToggle(w *gui.Window) {
	st := gui.State[State](w)
	st.AgentOpen = !st.AgentOpen
	if st.AgentOpen {
		st.AgentKeepContent = true
		c.restoreAgentMode(st)
		c.syncAgentProviderSelection(st)
		c.AgentEnsureLoaded(w)
	}
	c.slideAgentDock(w, st.AgentOpen)
}

// slideAgentDock animates the divider between open and closed. It moves
// the same Splitter ratio a drag writes, so the slide and the user's
// resize share one value instead of two competing ones.
//
// The starting value is written before the tween is added: the frame
// that runs between the toggle and the first tween tick otherwise
// renders whatever AgentRatio held (0 → the default), which showed the
// dock popping to full width before sliding in.
func (c *Controller) slideAgentDock(w *gui.Window, open bool) {
	st := gui.State[State](w)
	rest := AgentRestRatio(st)
	var from, to float32
	if open {
		// Grow in from the collapsed edge to the remembered split.
		from, to = 1, rest
	} else {
		// Slide out to the collapsed edge, starting where the dock is.
		from, to = AgentSplitRatio(st), 1
	}
	st.AgentRatio = from
	w.AnimationAdd(&gui.TweenAnimation{
		AnimID:   AgentSlideAnimID,
		From:     from,
		To:       to,
		Duration: SidebarSlideDuration,
		Easing:   gui.EaseInOutCubic,
		OnValue: func(v float32, win *gui.Window) {
			gui.State[State](win).AgentRatio = v
		},
		OnDone: func(win *gui.Window) {
			s := gui.State[State](win)
			if s.AgentOpen {
				// Land exactly on the user's split so the next drag
				// starts from the visible edge.
				s.AgentRatio = rest
				return
			}
			// Closed rest is the collapsed edge, not a stored ratio.
			s.AgentRatio = 0
		},
	})
}

// AgentOpenPanel opens the panel (used by deep links / first enable).
func (c *Controller) AgentOpenPanel(w *gui.Window) {
	st := gui.State[State](w)
	if !st.AgentOpen {
		st.AgentOpen = true
		st.AgentKeepContent = true
		c.restoreAgentMode(st)
	}
	c.syncAgentProviderSelection(st)
	c.AgentEnsureLoaded(w)
}

// AgentEnsureLoaded lazily creates/loads the chat transcript for the selected
// session. Safe to call repeatedly; it no-ops while a load is in flight.
func (c *Controller) AgentEnsureLoaded(w *gui.Window) {
	st := gui.State[State](w)
	svc := c.agentService()
	if svc == nil {
		return
	}
	c.syncAgentProviderSelection(st)
	if st.AgentChat != nil && st.AgentChat.SessionID == st.AgentSessionID && st.AgentSessionID != "" {
		return
	}
	want := st.AgentSessionID
	go func() {
		sessions, err := svc.ListSessions(50)
		if err != nil {
			c.logger.Warn("agent list sessions", zap.Error(err))
		}
		id := want
		found := false
		for _, s := range sessions {
			if s.ID == id {
				found = true
				break
			}
		}
		var sess *agent.AISession
		if !found {
			if len(sessions) > 0 {
				id = sessions[0].ID
			} else {
				s, cerr := svc.CreateSession()
				if cerr != nil {
					c.logger.Error("agent create session", zap.Error(cerr))
					w.QueueCommand(func(w *gui.Window) {
						gui.State[State](w).AgentChat = agentmodel.NewChat("")
					})
					return
				}
				sessions = append([]*agent.AISession{s}, sessions...)
				id = s.ID
				sess = s
			}
		}
		msgs, merr := svc.ListMessages(id)
		if merr != nil {
			c.logger.Warn("agent list messages", zap.Error(merr))
		}
		if sess == nil {
			sess, _ = svc.GetSession(id)
		}
		title := ""
		if sess != nil {
			title = sess.Title
		}
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			// A newer selection may have superseded this load.
			if st.AgentChat != nil && st.AgentChat.SessionID != "" && st.AgentChat.SessionID != id && st.AgentSessionID != id {
				return
			}
			st.AgentSessionID = id
			st.AgentSessions = sessions
			chat := agentmodel.NewChat(id)
			chat.SessionTitle = title
			if len(msgs) > 0 {
				chat.Load(msgs, c.userDataDir())
			}
			st.AgentChat = chat
		})
	}()
}

func (c *Controller) userDataDir() string {
	if c.store == nil {
		return ""
	}
	return c.store.UserDataDir()
}

func chatAttachmentsFromUI(atts []agentmodel.Attachment) []agent.ChatAttachment {
	out := make([]agent.ChatAttachment, len(atts))
	for i, a := range atts {
		out[i] = agent.ChatAttachment{
			DataURL:  a.DataURL,
			Path:     a.Path,
			Filename: a.Filename,
			MIME:     a.MIME,
		}
	}
	return out
}

func hasDataURLAttachment(atts []agentmodel.Attachment) bool {
	for _, a := range atts {
		if a.DataURL != "" {
			return true
		}
	}
	return false
}

// AgentSelectSession switches the visible chat to another session.
func (c *Controller) AgentSelectSession(w *gui.Window, id string) {
	st := gui.State[State](w)
	if st.AgentSessionID == id {
		return
	}
	st.AgentSessionID = id
	st.AgentChat = nil
	c.AgentEnsureLoaded(w)
}

// AgentNewSession creates a fresh chat session and selects it.
func (c *Controller) AgentNewSession(w *gui.Window) {
	svc := c.agentService()
	if svc == nil {
		return
	}
	go func() {
		sess, err := svc.CreateSession()
		if err != nil {
			c.logger.Error("agent create session", zap.Error(err))
			return
		}
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			st.AgentSessions = append([]*agent.AISession{sess}, st.AgentSessions...)
			st.AgentSessionID = sess.ID
			chat := agentmodel.NewChat(sess.ID)
			chat.SessionTitle = sess.Title
			st.AgentChat = chat
		})
	}()
}

// AgentDeleteSession removes a chat session; the current one is replaced by a
// fresh session so the panel never points at a deleted id.
func (c *Controller) AgentDeleteSession(w *gui.Window, id string) {
	svc := c.agentService()
	if svc == nil || id == "" {
		return
	}
	go func() {
		if err := svc.DeleteSession(id); err != nil {
			c.logger.Warn("agent delete session", zap.Error(err))
		}
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			kept := st.AgentSessions[:0]
			for _, s := range st.AgentSessions {
				if s.ID != id {
					kept = append(kept, s)
				}
			}
			st.AgentSessions = kept
			if st.AgentSessionID == id {
				st.AgentSessionID = ""
				st.AgentChat = nil
				c.AgentEnsureLoaded(w)
			}
		})
	}()
}

// AgentSend submits the composer text and optional attachments (Path and/or
// DataURL). Pasted images must leave Path empty so the engine copies them.
func (c *Controller) AgentSend(text string, atts []agentmodel.Attachment) {
	w := c.Window()
	if w == nil {
		return
	}
	st := gui.State[State](w)
	chat := st.AgentChat
	svc := c.agentService()
	if chat == nil || chat.SessionID == "" || chat.Running || svc == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	copied := append([]agentmodel.Attachment(nil), atts...)
	send := func(*gui.Window) {
		c.agentSendUnlocked(text, copied)
	}
	if svc.NeedsVaultForProvider(st.AgentSelectedProviderID) {
		c.withVault(w, i18n.T("password.decrypt_api_key"), send, func(win *gui.Window) {
			restoreAgentComposer(win, text, copied)
		})
		return
	}
	send(w)
}

func restoreAgentComposer(w *gui.Window, text string, atts []agentmodel.Attachment) {
	st := gui.State[State](w)
	st.AgentDraft = text
	st.AgentAttachments = append([]agentmodel.Attachment(nil), atts...)
}

func (c *Controller) agentSendUnlocked(text string, atts []agentmodel.Attachment) {
	w := c.Window()
	if w == nil {
		return
	}
	st := gui.State[State](w)
	chat := st.AgentChat
	svc := c.agentService()
	if chat == nil || chat.SessionID == "" || chat.Running || svc == nil {
		return
	}
	sshCtx := c.agentBind(st)
	mode := ai.NormalizeMode(st.AgentMode)
	chat.AppendUser(text, atts)
	st.AgentModeMenuOpen = false
	chat.BeginRun("")
	dataDir := c.userDataDir()
	reqAtts := chatAttachmentsFromUI(atts)
	providerID := st.AgentSelectedProviderID
	go func() {
		_, err := svc.Chat(&agent.ChatRequest{
			SessionID:   chat.SessionID,
			NewMessage:  text,
			Attachments: reqAtts,
			SSHContext:  sshCtx,
			Mode:        mode,
			ProviderID:  providerID,
		})
		cancelled := errors.Is(err, agent.ErrGenerationStopped)
		// Only pasted DataURLs need a post-send Path swap; picker paths are final.
		var persisted []agentmodel.Attachment
		foundPersisted := false
		if hasDataURLAttachment(atts) {
			if msgs, merr := svc.ListMessages(chat.SessionID); merr == nil {
				for i := len(msgs) - 1; i >= 0; i-- {
					m := msgs[i]
					if m != nil && m.Role == ai.RoleUser && m.Content == text {
						persisted = agentmodel.AttachmentsFromParts(dataDir, m.Parts)
						foundPersisted = true
						break
					}
				}
			}
		}
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			if st.AgentChat != chat {
				return
			}
			if foundPersisted {
				chat.ReplaceLastUserAttachments(persisted)
			}
			chat.EndRun(cancelled)
			if err != nil && !cancelled {
				c.toast(gui.ToastError, i18n.T("ai.chat.load_failed"), errtext.Text(err))
			}
			c.agentRefreshSessions(w)
		})
	}()
}

// AgentStop cancels the in-flight generation for the current session.
func (c *Controller) AgentStop() {
	w := c.Window()
	if w == nil {
		return
	}
	st := gui.State[State](w)
	chat := st.AgentChat
	svc := c.agentService()
	if chat == nil || !chat.Running || svc == nil {
		return
	}
	if err := svc.StopGeneration(chat.SessionID); err != nil {
		c.logger.Debug("agent stop", zap.Error(err))
	}
}

// AgentRespondApproval answers a pending tool approval (live or cold resume).
func (c *Controller) AgentRespondApproval(approvalID string, approved bool, reason string) {
	w := c.Window()
	if w == nil {
		return
	}
	st := gui.State[State](w)
	chat := st.AgentChat
	svc := c.agentService()
	if chat == nil || approvalID == "" || svc == nil {
		return
	}
	// Ask keeps Agent-only cards read-only: approve is a no-op for writes,
	// plan changes, and MCP tools with readOnlyHint=false.
	if approved {
		if ap := chat.Approval(approvalID); ap != nil && ai.IsAskMode(st.AgentMode) && !c.AgentAskAllowsTool(ap.ToolName) {
			return
		}
	}
	respond := func(*gui.Window) {
		sshCtx := c.agentBind(gui.State[State](w))
		mode := ai.NormalizeMode(gui.State[State](w).AgentMode)
		go func() {
			if err := svc.RespondToolApproval(&agent.ToolApprovalRequest{
				SessionID:  chat.SessionID,
				ApprovalID: approvalID,
				Approved:   approved,
				Reason:     reason,
				SSHContext: sshCtx,
				Mode:       mode,
			}); err != nil {
				c.logger.Warn("agent approval respond", zap.Error(err))
			}
		}()
		var toolCallID string
		if ap := chat.Approval(approvalID); ap != nil {
			toolCallID = ap.ToolCallID
		}
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			if st.AgentChat != chat {
				return
			}
			st.AgentChat.RemoveApproval(approvalID)
			if !approved && toolCallID != "" {
				st.AgentChat.SetToolStatus(toolCallID, agentmodel.ToolDenied)
			}
			if approved {
				if toolCallID != "" {
					st.AgentChat.SetToolStatus(toolCallID, agentmodel.ToolRunning)
				}
				// Live runs already stream into a running bubble; cold
				// resume (approval answered after reload) starts one now.
				st.AgentModeMenuOpen = false
				st.AgentChat.BeginRun("")
			}
		})
	}
	// Cold resume (after restart) must decrypt the API key before Genkit
	// can continue; a live run already had the vault open to start.
	if !chat.Running && svc.NeedsVault() {
		c.withVault(w, i18n.T("password.decrypt_api_key"), respond, nil)
		return
	}
	respond(w)
}

// AgentRunCommandInTerminal approves a pending run_ssh_command approval and
// types the command into the bound terminal's PTY instead of the exec
// channel. Order matters: the chat card is dismissed first so a double click
// cannot inject the command twice, then the bytes are sent, then the
// approval is answered with Terminal=true (the tool skips exec and all
// terminal echo regardless of the EchoSSHCommands setting).
func (c *Controller) AgentRunCommandInTerminal(approvalID string) {
	w := c.Window()
	if w == nil {
		return
	}
	st := gui.State[State](w)
	chat := st.AgentChat
	svc := c.agentService()
	if chat == nil || approvalID == "" || svc == nil {
		return
	}
	ap := chat.Approval(approvalID)
	if ap == nil || ap.ToolName != "run_ssh_command" {
		return
	}
	var in struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(ap.Input, &in); err != nil {
		c.toast(gui.ToastError, i18n.T("ai.chat.run_in_terminal"), i18n.T("ai.chat.invalid_command"))
		return
	}
	cmd := strings.TrimSpace(in.Command)
	if cmd == "" || strings.ContainsAny(cmd, "\r\n") {
		c.toast(gui.ToastError, i18n.T("ai.chat.run_in_terminal"), i18n.T("ai.chat.invalid_command"))
		return
	}
	if !c.AgentTerminalAvailable(st) {
		c.toast(gui.ToastError, i18n.T("ai.chat.run_in_terminal"), i18n.T("ai.chat.no_terminal"))
		return
	}
	sshCtx := c.agentBind(st)
	if sshCtx == nil || sshCtx.LinkID == "" {
		c.toast(gui.ToastError, i18n.T("ai.chat.run_in_terminal"), i18n.T("ai.chat.no_terminal"))
		return
	}
	// AgentTerminalAvailable already proved TermFor(tab.SessID) != nil and
	// agentBind returns that same SessID as LinkID — no await between, so tm
	// cannot be nil here.
	tm := c.TermFor(sshCtx.LinkID)

	// Dismiss the card before typing so repeat clicks find no pending
	// approval (a queued removal would let a second click in the same frame
	// inject the command twice).
	toolCallID := ap.ToolCallID
	chat.RemoveApproval(approvalID)
	w.QueueCommand(func(w *gui.Window) {
		st := gui.State[State](w)
		if st.AgentChat != chat {
			return
		}
		if toolCallID != "" {
			chat.SetToolStatus(toolCallID, agentmodel.ToolRunning)
		}
		st.AgentModeMenuOpen = false
		chat.BeginRun("")
	})

	tm.SendInput([]byte(cmd+"\r"), term.InputKey)

	mode := ai.NormalizeMode(st.AgentMode)
	go func() {
		if err := svc.RespondToolApproval(&agent.ToolApprovalRequest{
			SessionID:  chat.SessionID,
			ApprovalID: approvalID,
			Approved:   true,
			Terminal:   true,
			SSHContext: sshCtx,
			Mode:       mode,
		}); err != nil {
			c.logger.Warn("agent terminal approval respond", zap.Error(err))
		}
	}()
}

// AgentTerminalAvailable reports whether the active (assistant-bound) tab has
// a connected session with a live terminal pane the AI can type into. Any
// terminal protocol qualifies; the AI picks tools from the protocol described
// in its prompt.
func (c *Controller) AgentTerminalAvailable(st *State) bool {
	tab := st.Active()
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return false
	}
	if tab.Status != TabStatusConnected {
		return false
	}
	return c.TermFor(tab.SessID) != nil
}

// agentBind resolves the active terminal tab into an SSHContext for the
// service. Returns nil when no live session tab is active or the protocol is
// not agent-capable.
func (c *Controller) agentBind(st *State) *agent.SSHContext {
	tab := st.Active()
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return nil
	}
	switch tab.Protocol {
	case termio.ProtocolSSH:
		sess, err := c.sshMgr.GetSession(tab.SessID)
		if err != nil || sess == nil {
			return nil
		}
		ep := sess.Endpoint()
		return &agent.SSHContext{LinkID: tab.SessID, Host: ep.Host, Port: ep.Port, User: ep.User}
	case termio.ProtocolSerial:
		return &agent.SSHContext{LinkID: tab.SessID}
	default:
		return nil
	}
}

// AgentBindInfo describes the terminal the next run will bind to, for the
// panel header. status is "connected" | "connecting" | "" (unbound).
func (c *Controller) AgentBindInfo(st *State) (label, status string, sessID string) {
	tab := st.Active()
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return "", "", ""
	}
	switch tab.Status {
	case TabStatusConnected:
		status = "connected"
	case TabStatusConnecting:
		status = "connecting"
	default:
		status = ""
	}
	sessID = tab.SessID
	switch tab.Protocol {
	case termio.ProtocolSSH:
		if sess, err := c.sshMgr.GetSession(tab.SessID); err == nil && sess != nil {
			ep := sess.Endpoint()
			user := ep.User
			if user == "" {
				user = "?"
			}
			if ep.Port > 0 {
				label = fmt.Sprintf("%s@%s:%d", user, ep.Host, ep.Port)
			} else {
				label = fmt.Sprintf("%s@%s", user, ep.Host)
			}
		}
	case termio.ProtocolSerial:
		if sess, err := c.serialMgr.GetSession(tab.SessID); err == nil && sess != nil {
			label = fmt.Sprintf("%s @ %d", sess.Device(), sess.BaudRate())
		}
	}
	return label, status, sessID
}

// agentRefreshSessions reloads the picker list after a run (order / titles from DB).
func (c *Controller) agentRefreshSessions(w *gui.Window) {
	svc := c.agentService()
	if svc == nil {
		return
	}
	go func() {
		sessions, err := svc.ListSessions(50)
		if err != nil {
			return
		}
		w.QueueCommand(func(w *gui.Window) {
			st := gui.State[State](w)
			st.AgentSessions = sessions
			if st.AgentChat == nil {
				return
			}
			for _, sess := range sessions {
				if sess != nil && sess.ID == st.AgentChat.SessionID {
					st.AgentChat.SessionTitle = sess.Title
					return
				}
			}
		})
	}()
}
