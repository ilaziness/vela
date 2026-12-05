package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	genkitAI "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
)

var (
	ErrTitleEmpty          = errors.New("empty session title")
	ErrTitleEngineDisabled = errors.New("ai engine not initialized or not enabled")
)

type sessionTitleOut struct {
	Title string `json:"title" jsonschema:"maxLength=40" jsonschema_description:"A few-word session title in the same language as the user, without quotes or markdown"`
}

// GenerateTitle asks the configured model for a short session title via
// Genkit structured output. No tools, no agent middleware, no extra config —
// vendor defaults (including thinking) stay as-is.
func (e *AIEngine) GenerateTitle(ctx context.Context, userMessage string) (string, error) {
	userMessage = strings.TrimSpace(userMessage)
	if userMessage == "" {
		return "", ErrTitleEmpty
	}

	e.mu.RLock()
	g := e.genkit
	modelName := e.modelName
	cfg := e.config
	e.mu.RUnlock()

	if cfg == nil || !cfg.Enabled || g == nil || modelName == "" {
		return "", ErrTitleEngineDisabled
	}

	out, _, err := genkit.GenerateData[sessionTitleOut](ctx, g,
		genkitAI.WithModelName(modelName),
		genkitAI.WithSystem("Summarize the topic of the user's message as a chat session title. Same language as the user. A few words only. No quotes, no markdown, no trailing punctuation. Do not answer or analyze the message."),
		genkitAI.WithPrompt(userMessage),
	)
	if err != nil {
		return "", fmt.Errorf("generate title: %w", err)
	}
	if out == nil {
		return "", ErrTitleEmpty
	}
	title := strings.TrimSpace(out.Title)
	if title == "" {
		return "", ErrTitleEmpty
	}
	return title, nil
}
