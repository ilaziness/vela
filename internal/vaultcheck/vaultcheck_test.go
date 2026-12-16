package vaultcheck

import (
	"testing"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/secret"
)

func TestHasEncryptedSecretsConfig(t *testing.T) {
	store := &config.Store{Config: &config.Config{}}
	if HasEncryptedSecrets(store, nil) {
		t.Fatal("empty config should have no secrets")
	}
	store.Config.AI.APIKeyEncrypted = "cipher"
	if !HasEncryptedSecrets(store, nil) {
		t.Fatal("API key ciphertext should count")
	}
	store2 := &config.Store{Config: &config.Config{
		AI: ai.Config{Providers: []ai.ProviderConfig{{ID: "p1", Provider: ai.ProviderOpenAI, APIKeyEncrypted: "cipher"}}},
	}}
	if !HasEncryptedSecrets(store2, nil) {
		t.Fatal("multi-provider API key ciphertext should count")
	}
}

func TestProbePasswordConfig(t *testing.T) {
	enc, err := secret.Encrypt("master", "api-key-value")
	if err != nil {
		t.Fatal(err)
	}
	store := &config.Store{Config: &config.Config{
		AI: ai.Config{Providers: []ai.ProviderConfig{{ID: "p1", Provider: ai.ProviderOpenAI, APIKeyEncrypted: enc}}},
	}}
	if !ProbePassword(store, nil, "master") {
		t.Fatal("correct password should probe ok")
	}
	if ProbePassword(store, nil, "wrong") {
		t.Fatal("wrong password should fail probe")
	}
}
