package ai

import (
	"context"
	"slices"
	"testing"

	genkitAI "github.com/firebase/genkit/go/ai"

	"github.com/ilaziness/vela/internal/ai/tool"
)

type stubSSH struct{}

func (stubSSH) Exec(context.Context, string, string) (string, error) { return "", nil }
func (stubSSH) Annotate(context.Context, string, string) error       { return nil }

func fullToolDeps() tool.Deps {
	return tool.Deps{
		LinkID:      "link-1",
		SSH:         stubSSH{},
		Screen:      func(context.Context, int) (string, error) { return "screen", nil },
		AllowedDirs: []string{"/data"},
		WebSearch:   tool.WebSearchRuntime{Provider: tool.SearchTavily, APIKey: "k"},
	}
}

func toolSet() tool.Set {
	return tool.Set{
		Plan:     genkitAI.ToolName(tool.UpsertPlan),
		SSH:      genkitAI.ToolName(tool.RunSSHCommand),
		Read:     genkitAI.ToolName(tool.ReadLocalFile),
		Write:    genkitAI.ToolName(tool.WriteLocalFile),
		List:     genkitAI.ToolName(tool.ListLocalDirectory),
		Search:   genkitAI.ToolName(tool.WebSearch),
		Terminal: genkitAI.ToolName(tool.ReadTerminal),
	}
}

func snapWithMCPAndSkill() CatalogSnapshot {
	mcp := genkitAI.NewTool("mcp_remote", "demo", func(_ *genkitAI.ToolContext, _ map[string]any) (string, error) {
		return "", nil
	})
	return CatalogSnapshot{
		MCPTools: []genkitAI.Tool{mcp},
		Skills:   []EnabledSkill{{Name: "demo", Path: "missing"}},
	}
}

func TestCollectActiveToolsAskAndAgent(t *testing.T) {
	tools := toolSet()
	deps := fullToolDeps()
	snap := snapWithMCPAndSkill()

	_, askNames, askMCP := collectActiveTools(tools, deps, snap, ModeAsk)
	wantAsk := []string{tool.ReadTerminal, tool.ReadLocalFile, tool.ListLocalDirectory, tool.WebSearch}
	if !sameNames(askNames, wantAsk) {
		t.Fatalf("ask tools = %v, want %v", askNames, wantAsk)
	}
	if len(askMCP) != 0 {
		t.Fatalf("ask mcp = %v, want empty", askMCP)
	}
	for _, forbidden := range []string{tool.WriteLocalFile, tool.RunSSHCommand, tool.UpsertPlan, "use_skill", "mcp_remote"} {
		if slices.Contains(askNames, forbidden) {
			t.Fatalf("ask tools include %s: %v", forbidden, askNames)
		}
	}
	if skillsMounted(ModeAsk, snap) {
		t.Fatal("ask must not mount skills")
	}

	_, agentNames, agentMCP := collectActiveTools(tools, deps, snap, ModeAgent)
	wantAgent := []string{
		tool.UpsertPlan, tool.RunSSHCommand, tool.ReadTerminal,
		tool.ReadLocalFile, tool.WriteLocalFile, tool.ListLocalDirectory, tool.WebSearch,
	}
	if !sameNames(agentNames, wantAgent) {
		t.Fatalf("agent tools = %v, want %v", agentNames, wantAgent)
	}
	if !slices.Contains(agentMCP, "mcp_remote") {
		t.Fatalf("agent mcp = %v, want mcp_remote", agentMCP)
	}
	if !skillsMounted(ModeAgent, snap) {
		t.Fatal("agent should mount skills when the catalog has some")
	}

	// Unknown and empty modes follow the Ask default (no preference).
	_, emptyNames, emptyMCP := collectActiveTools(tools, deps, snap, "")
	if !sameNames(emptyNames, wantAsk) || len(emptyMCP) != 0 {
		t.Fatalf("empty mode tools = %v mcp = %v, want ask set", emptyNames, emptyMCP)
	}
}

func TestCollectActiveToolsAskOmitsDisabledReads(t *testing.T) {
	_, names, mcp := collectActiveTools(toolSet(), tool.Deps{}, snapWithMCPAndSkill(), ModeAsk)
	if len(names) != 0 || len(mcp) != 0 {
		t.Fatalf("ask with nothing enabled = %v mcp %v", names, mcp)
	}
}

func TestAskDoesNotMountSkillsMiddleware(t *testing.T) {
	e := &AIEngine{}
	snap := snapWithMCPAndSkill()
	mounted := mountNameSet([]string{tool.ReadLocalFile}, nil, ModeAsk, snap)
	mw, cleanup, err := e.buildRunMiddleware(snap, "", 0, nil, ModeAsk, mounted)
	if err != nil {
		t.Fatalf("ask middleware: %v", err)
	}
	if cleanup != nil {
		t.Fatal("ask must not create a skills overlay")
	}
	if len(mw) != 3 {
		t.Fatalf("ask middleware count = %d, want stream + mode gate + approval", len(mw))
	}
	if _, ok := mw[1].(modeToolGate); !ok {
		t.Fatalf("ask middleware[1] = %T, want modeToolGate", mw[1])
	}
	if _, _, err := e.buildRunMiddleware(snap, "", 0, nil, ModeAgent, nil); err == nil {
		t.Fatal("agent with skills and an empty data dir should try to mount skills")
	}
}

func sameNames(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	g := slices.Clone(got)
	w := slices.Clone(want)
	slices.Sort(g)
	slices.Sort(w)
	return slices.Equal(g, w)
}
