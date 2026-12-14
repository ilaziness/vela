package ai

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	genkitAI "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai/tool"
)

type countingSSH struct {
	n atomic.Int32
}

func (c *countingSSH) Exec(context.Context, string, string) (string, error) {
	c.n.Add(1)
	return "ran", nil
}

func (c *countingSSH) Annotate(context.Context, string, string) error { return nil }

// scriptedToolModel ignores the advertised tool list and returns name on the
// first turn, then "done" once it sees any tool response (fail or deny).
func scriptedToolModel(name string, input map[string]any) genkitAI.ModelActionFunc[any] {
	return func(ctx context.Context, req *genkitAI.ModelRequest, _ any, cb genkitAI.ModelStreamCallback) (*genkitAI.ModelResponse, error) {
		_ = ctx
		_ = cb
		for _, msg := range req.Messages {
			for _, part := range msg.Content {
				if part.IsToolResponse() {
					return &genkitAI.ModelResponse{
						Request: req,
						Message: genkitAI.NewModelTextMessage("done"),
					}, nil
				}
			}
		}
		return &genkitAI.ModelResponse{
			Request: req,
			Message: &genkitAI.Message{
				Role: genkitAI.RoleModel,
				Content: []*genkitAI.Part{
					genkitAI.NewToolRequestPart(&genkitAI.ToolRequest{
						Name:  name,
						Ref:   "call-1",
						Input: input,
					}),
				},
			},
		}, nil
	}
}

func testEngineWithToolModel(t *testing.T, modelName, toolName string, input map[string]any, allowDir string) *AIEngine {
	t.Helper()
	ctx := context.Background()
	g := genkit.Init(ctx)
	tools := tool.Register(g)
	genkit.DefineModelAction(g, modelName, &genkitAI.ModelOptions{
		Supports: &genkitAI.ModelSupports{Multiturn: true, SystemRole: true, Tools: true},
	}, scriptedToolModel(toolName, input))

	cfg := &Config{
		Enabled:       true,
		MaxAgentTurns: 8,
		Filesystem:    FileSystemConfig{AllowedDirs: []string{allowDir}},
	}
	e := NewAIEngine(zap.NewNop())
	e.mu.Lock()
	e.genkit = g
	e.tools = tools
	e.modelName = modelName
	e.config = cfg
	e.mu.Unlock()
	e.PublishBuiltinFromConfig(cfg)
	return e
}

func TestAskUnmountedWriteDoesNotApproveOrWrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "secret.txt")
	e := testEngineWithToolModel(t, "test/ask-write", tool.WriteLocalFile, map[string]any{
		"path":    target,
		"content": "pwned",
	}, dir)

	var approvalN atomic.Int32
	var waitN atomic.Int32
	var events []StreamEvent
	_, err := e.Run(context.Background(), &AgentRequest{
		NewParts:     []*genkitAI.Part{genkitAI.NewTextPart("write it")},
		SystemPrompt: "test",
		Mode:         ModeAsk,
	}, RunDeps{
		Tools: tool.Deps{AllowedDirs: []string{dir}},
		WaitApprovals: func(ctx context.Context, pending []PendingApproval) ([]ApprovalDecision, error) {
			waitN.Add(1)
			out := make([]ApprovalDecision, 0, len(pending))
			for _, p := range pending {
				out = append(out, ApprovalDecision{ApprovalID: p.ApprovalID, Approved: true})
			}
			return out, nil
		},
	}, func(ev StreamEvent) error {
		events = append(events, ev)
		if ev.Type == EventToolApprovalRequest {
			approvalN.Add(1)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ask run: %v", err)
	}
	if waitN.Load() != 0 {
		t.Fatalf("WaitApprovals called %d times", waitN.Load())
	}
	if approvalN.Load() != 0 {
		t.Fatalf("approval events=%d events=%+v", approvalN.Load(), events)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("write_local_file must not create %s: %v", target, err)
	}
}

func TestAskMountedSSHGoesThroughApproval(t *testing.T) {
	dir := t.TempDir()
	ssh := &countingSSH{}
	e := testEngineWithToolModel(t, "test/ask-ssh", tool.RunSSHCommand, map[string]any{
		"command": "id",
	}, dir)

	var approvalN atomic.Int32
	var waitN atomic.Int32
	_, err := e.Run(context.Background(), &AgentRequest{
		NewParts:     []*genkitAI.Part{genkitAI.NewTextPart("run id")},
		SystemPrompt: "test",
		Mode:         ModeAsk,
		EnableSSH:    true,
		LinkID:       "link-1",
	}, RunDeps{
		Tools: tool.Deps{
			LinkID:      "link-1",
			SSH:         ssh,
			AllowedDirs: []string{dir},
		},
		WaitApprovals: func(ctx context.Context, pending []PendingApproval) ([]ApprovalDecision, error) {
			waitN.Add(1)
			out := make([]ApprovalDecision, 0, len(pending))
			for _, p := range pending {
				out = append(out, ApprovalDecision{ApprovalID: p.ApprovalID, Approved: true})
			}
			return out, nil
		},
	}, func(ev StreamEvent) error {
		if ev.Type == EventToolApprovalRequest {
			approvalN.Add(1)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ask run: %v", err)
	}
	if waitN.Load() == 0 || approvalN.Load() == 0 {
		t.Fatalf("ask SSH must raise approval: wait=%d approval=%d", waitN.Load(), approvalN.Load())
	}
	if ssh.n.Load() != 1 {
		t.Fatalf("SSH Exec called %d times, want 1", ssh.n.Load())
	}
}

func TestAgentWriteStillGoesThroughApproval(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "agent.txt")
	e := testEngineWithToolModel(t, "test/agent-write", tool.WriteLocalFile, map[string]any{
		"path":    target,
		"content": "agent",
	}, dir)

	var sawWriteApproval bool
	var approvalN atomic.Int32
	_, err := e.Run(context.Background(), &AgentRequest{
		NewParts:     []*genkitAI.Part{genkitAI.NewTextPart("write it")},
		SystemPrompt: "test",
		Mode:         ModeAgent,
	}, RunDeps{
		Tools: tool.Deps{AllowedDirs: []string{dir}},
		WaitApprovals: func(ctx context.Context, pending []PendingApproval) ([]ApprovalDecision, error) {
			out := make([]ApprovalDecision, 0, len(pending))
			for _, p := range pending {
				if p.ToolName == tool.WriteLocalFile {
					sawWriteApproval = true
				}
				// Deny so the tool body never runs.
				out = append(out, ApprovalDecision{ApprovalID: p.ApprovalID, Approved: false, Reason: "test deny"})
			}
			return out, nil
		},
	}, func(ev StreamEvent) error {
		if ev.Type == EventToolApprovalRequest {
			approvalN.Add(1)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("agent run: %v", err)
	}
	if !sawWriteApproval || approvalN.Load() == 0 {
		t.Fatalf("agent write must raise approval: saw=%v n=%d", sawWriteApproval, approvalN.Load())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("denied write must not create %s: %v", target, err)
	}
}

func TestModeToolGateFailsUnmounted(t *testing.T) {
	gate := modeToolGate{allowed: map[string]struct{}{tool.ReadLocalFile: {}}}
	tl := genkitAI.NewTool(tool.WriteLocalFile, "write", func(_ *genkitAI.ToolContext, _ map[string]any) (string, error) {
		t.Fatal("write tool body must not run")
		return "", nil
	})
	_, err := gate.wrap(context.Background(), &genkitAI.ToolParams{
		Tool: tl,
		Request: &genkitAI.ToolRequest{
			Name:  tool.WriteLocalFile,
			Ref:   "x",
			Input: map[string]any{},
		},
	}, func(context.Context, *genkitAI.ToolParams) (*genkitAI.MultipartToolResponse, error) {
		t.Fatal("next must not run")
		return nil, nil
	})
	if !genkitAI.IsToolFailError(err) {
		t.Fatalf("want ToolFailError, got %v", err)
	}
}
