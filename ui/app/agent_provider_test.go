package app

import (
	"testing"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
)

func TestSyncAgentProviderSelectionDefaultsAndFallback(t *testing.T) {
	store := &config.Store{
		Config: &config.Config{
			General: config.GeneralConfig{UserDataDir: t.TempDir()},
			AI: ai.Config{
				Enabled: true,
				Providers: []ai.ProviderConfig{
					{ID: "p1", Provider: ai.ProviderOpenAI, Model: "gpt-4o"},
					{ID: "p2", Provider: ai.ProviderOllama, Model: "llama3.2"},
				},
			},
		},
	}
	svc := agent.New(agent.Deps{Store: store, Logger: zap.NewNop()})
	c := NewController(nil, nil, zap.NewNop())
	c.SetAgent(svc)
	c.SetBookmarkDial(BookmarkDialDeps{Store: store})

	st := &State{}
	c.syncAgentProviderSelection(st)
	if st.AgentSelectedProviderID != "p1" {
		t.Fatalf("first default = %q, want p1", st.AgentSelectedProviderID)
	}
	if store.AgentProviderID() != "p1" {
		t.Fatalf("persisted default = %q, want p1", store.AgentProviderID())
	}

	// Simulate selecting p2, then deleting p2 from config.
	if err := store.SetAgentProviderID("p2"); err != nil {
		t.Fatal(err)
	}
	st2 := &State{}
	c.syncAgentProviderSelection(st2)
	if st2.AgentSelectedProviderID != "p2" {
		t.Fatalf("restored = %q, want p2", st2.AgentSelectedProviderID)
	}

	store.Config.AI.Providers = store.Config.AI.Providers[:1]
	c.syncAgentProviderSelection(st2)
	if st2.AgentSelectedProviderID != "p1" {
		t.Fatalf("fallback after delete = %q, want p1", st2.AgentSelectedProviderID)
	}
	if store.AgentProviderID() != "p1" {
		t.Fatalf("persisted fallback = %q, want p1", store.AgentProviderID())
	}
}
