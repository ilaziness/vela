package ai

import (
	"context"
	"fmt"

	genkitAI "github.com/firebase/genkit/go/ai"
	genkitTool "github.com/firebase/genkit/go/ai/tool"
	"github.com/firebase/genkit/go/plugins/middleware"
)

// modeToolGate rejects tool calls whose names were not mounted for this
// turn. Ask mode relies on it: Genkit LookupTool resolves any tool that
// tool.Register defined at Init, so a model that invents write_local_file
// would otherwise reach ToolApproval and raise an approval card.
type modeToolGate struct {
	allowed map[string]struct{}
}

func (g modeToolGate) Name() string { return "vela/mode-tool-gate" }

func (g modeToolGate) New(ctx context.Context) (*genkitAI.Hooks, error) {
	_ = ctx
	return &genkitAI.Hooks{WrapTool: g.wrap}, nil
}

func (g modeToolGate) wrap(
	ctx context.Context,
	params *genkitAI.ToolParams,
	next genkitAI.ToolNext,
) (*genkitAI.MultipartToolResponse, error) {
	if params == nil || params.Tool == nil {
		return next(ctx, params)
	}
	name := params.Tool.Name()
	if _, ok := g.allowed[name]; ok {
		return next(ctx, params)
	}
	return nil, genkitTool.Fail(ctx, fmt.Errorf("tool %q is not available in Ask mode", name))
}

// mountNameSet is the tool names collectActiveTools (+ Skills when mounted)
// exposed to this turn. Ask gates every other name.
func mountNameSet(builtin, mcp []string, mode string, snap CatalogSnapshot) map[string]struct{} {
	out := make(map[string]struct{}, len(builtin)+len(mcp)+1)
	for _, n := range builtin {
		if n != "" {
			out[n] = struct{}{}
		}
	}
	for _, n := range mcp {
		if n != "" {
			out[n] = struct{}{}
		}
	}
	if skillsMounted(mode, snap) {
		out[middleware.SkillToolName] = struct{}{}
	}
	return out
}
