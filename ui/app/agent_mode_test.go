package app

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	agentmodel "github.com/ilaziness/vela/ui/agent/model"
)

func TestAgentSetModeKeepsDraftAndPersists(t *testing.T) {
	st := &State{
		AgentDraft:       "draft",
		AgentAttachments: []agentmodel.Attachment{{Filename: "a.txt"}},
		AgentChat:        agentmodel.NewChat("s1"),
	}
	st.AgentChat.AppendUser("hello", nil)
	w := newTestWindow(t, st)
	dir := t.TempDir()
	store := &config.Store{Config: &config.Config{
		General: config.GeneralConfig{UserDataDir: dir},
		AI:      ai.Config{Enabled: true, Provider: ai.ProviderOpenAI, Model: "gpt-4o"},
	}}
	c := NewController(nil, nil, zap.NewNop())
	c.SetWindow(w)
	c.SetAgent(agent.New(agent.Deps{Store: store, Logger: zap.NewNop()}))
	c.SetBookmarkDial(BookmarkDialDeps{Store: store})

	if store.AgentMode() != AgentModeAsk {
		t.Fatalf("empty preference = %q, want ask", store.AgentMode())
	}
	c.AgentSetMode(w, AgentModeAgent)
	if st.AgentMode != AgentModeAgent || st.AgentDraft != "draft" || len(st.AgentAttachments) != 1 || len(st.AgentChat.Messages) != 1 {
		t.Fatalf("mode=%q draft=%q atts=%d msgs=%d", st.AgentMode, st.AgentDraft, len(st.AgentAttachments), len(st.AgentChat.Messages))
	}
	if store.AgentMode() != AgentModeAgent {
		t.Fatalf("stored mode = %q", store.AgentMode())
	}
	restored := &State{}
	c.restoreAgentMode(restored)
	if restored.AgentMode != AgentModeAgent {
		t.Fatalf("restored mode = %q, want agent", restored.AgentMode)
	}

	st.AgentChat.Running = true
	c.AgentSetMode(w, AgentModeAsk)
	if st.AgentMode != AgentModeAgent {
		t.Fatalf("running switch changed mode to %q", st.AgentMode)
	}
}

func TestAgentModeShortcutInactiveWithoutFocus(t *testing.T) {
	st := &State{AgentOpen: true, AgentChat: agentmodel.NewChat("s1")}
	w := newTestWindow(t, st)
	store := &config.Store{Config: &config.Config{
		General: config.GeneralConfig{UserDataDir: t.TempDir()},
		AI:      ai.Config{Enabled: true, Provider: ai.ProviderOpenAI, Model: "gpt-4o"},
	}}
	c := NewController(nil, nil, zap.NewNop())
	c.SetWindow(w)
	c.SetAgent(agent.New(agent.Deps{Store: store, Logger: zap.NewNop()}))
	w.SetView(func(*gui.Window) gui.View {
		return gui.Label("no composer", gui.CurrentTheme().TextStyleBody)
	})
	_ = w.TestRender(nil)
	if c.AgentModeShortcutActive(w) {
		t.Fatal("shortcut must stay inactive when the composer is not focused")
	}
	st.AgentOpen = false
	if c.AgentModeShortcutActive(w) {
		t.Fatal("shortcut must stay inactive when the sidebar is closed")
	}
}
