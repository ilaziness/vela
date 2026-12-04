package app

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/secret"
	agentmodel "github.com/ilaziness/vela/ui/agent/model"
)

func TestWithVaultUnlockedRunsImmediately(t *testing.T) {
	st := &State{}
	w := newTestWindow(t, st)
	vault := secret.NewVault()
	vault.Set("pw")
	store := &config.Store{Config: &config.Config{
		General: config.GeneralConfig{UserDataDir: t.TempDir()},
	}}
	c := NewController(nil, nil, zap.NewNop())
	c.SetWindow(w)
	c.SetBookmarkDial(BookmarkDialDeps{Vault: vault, Store: store})

	ran := false
	c.withVault(w, "reason", func(*gui.Window) { ran = true }, nil)
	if !ran {
		t.Fatal("expected immediate run when vault is already unlocked")
	}
	if w.DialogIsVisible() {
		t.Fatal("unlock dialog must not appear")
	}
}

func TestAgentSendPromptsVaultWhenAPIKeyEncrypted(t *testing.T) {
	chat := agentmodel.NewChat("s1")
	st := &State{AgentChat: chat, AgentSessionID: "s1"}
	w := newTestWindow(t, st)
	store := &config.Store{Config: &config.Config{
		General: config.GeneralConfig{UserDataDir: t.TempDir()},
		AI: ai.Config{
			Enabled:         true,
			Provider:        ai.ProviderOpenAI,
			Model:           "gpt-4o",
			APIKeyEncrypted: "cipher",
		},
	}}
	vault := secret.NewVault()
	svc := agent.New(agent.Deps{Store: store, Vault: vault, Logger: zap.NewNop()})
	c := NewController(nil, nil, zap.NewNop())
	c.SetWindow(w)
	c.SetAgent(svc)
	c.SetBookmarkDial(BookmarkDialDeps{Vault: vault, Store: store})

	c.AgentSend("hello", nil)
	if !w.DialogIsVisible() {
		t.Fatal("expected vault unlock dialog before sending")
	}
	if len(chat.Messages) != 0 {
		t.Fatal("must not append the user message until the vault is unlocked")
	}
	if chat.Running {
		t.Fatal("must not start a run until the vault is unlocked")
	}

	w.DialogDismiss()
	c.cancelVaultUnlock(w)
	if st.AgentDraft != "hello" {
		t.Fatalf("draft after cancel = %q, want hello", st.AgentDraft)
	}
	if w.DialogIsVisible() {
		t.Fatal("dialog should be dismissed")
	}
}
