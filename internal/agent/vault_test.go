package agent

import (
	"testing"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/secret"
	"github.com/ilaziness/vela/internal/usererr"
)

func TestDecryptAPIKeyRequiresVault(t *testing.T) {
	s := New(Deps{Vault: secret.NewVault(), Logger: zap.NewNop()})
	_, err := s.decryptAPIKey("cipher")
	ue, ok := usererr.As(err)
	if !ok || ue.Code != "error.password_not_entered" {
		t.Fatalf("err=%v", err)
	}
}

func TestNeedsVaultFollowsConfig(t *testing.T) {
	store := &config.Store{Config: &config.Config{
		AI: ai.Config{Enabled: true, Provider: ai.ProviderOpenAI, APIKeyEncrypted: "cipher"},
	}}
	s := New(Deps{Store: store, Logger: zap.NewNop()})
	if !s.NeedsVault() {
		t.Fatal("expected NeedsVault")
	}
	store.Config.AI.Provider = ai.ProviderOllama
	store.Config.AI.APIKeyEncrypted = ""
	if s.NeedsVault() {
		t.Fatal("ollama without search key must not need vault")
	}
}
