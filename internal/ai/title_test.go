package ai

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"
)

func TestGenerateTitleEmptyMessage(t *testing.T) {
	e := NewAIEngine(zap.NewNop())
	e.config = &Config{Enabled: true, Provider: ProviderOllama, Model: "llama3.2"}
	_, err := e.GenerateTitle(context.Background(), "  ")
	if !errors.Is(err, ErrTitleEmpty) {
		t.Fatalf("err=%v want ErrTitleEmpty", err)
	}
}

func TestGenerateTitleDisabledEngine(t *testing.T) {
	e := NewAIEngine(zap.NewNop())
	_, err := e.GenerateTitle(context.Background(), "hello")
	if !errors.Is(err, ErrTitleEngineDisabled) {
		t.Fatalf("err=%v want ErrTitleEngineDisabled", err)
	}
}
