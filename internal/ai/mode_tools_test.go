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
	writeMCP := genkitAI.NewTool("srv_mutate", "write", func(_ *genkitAI.ToolContext, _ map[string]any) (string, error) {
		return "", nil
	})
	failedMCP := genkitAI.NewTool("bad_tool", "unknown", func(_ *genkitAI.ToolContext, _ map[string]any) (string, error) {
		return "", nil
	})
	snap := snapWithMCPAndSkill()
	snap.MCPTools = append(snap.MCPTools, writeMCP, failedMCP)
	snap.MCPAskDenied = map[string]struct{}{
		"srv_mutate": {},
		"bad_tool":   {},
	}

	_, askNames, askMCP := collectActiveTools(tools, deps, snap, ModeAsk)
	wantAsk := []string{
		tool.RunSSHCommand, tool.ReadTerminal, tool.ReadLocalFile,
		tool.ListLocalDirectory, tool.WebSearch,
	}
	if !sameNames(askNames, wantAsk) {
		t.Fatalf("ask tools = %v, want %v", askNames, wantAsk)
	}
	if !sameNames(askMCP, []string{"mcp_remote"}) {
		t.Fatalf("ask mcp = %v, want [mcp_remote]", askMCP)
	}
	for _, forbidden := range []string{tool.WriteLocalFile, tool.UpsertPlan, "srv_mutate", "bad_tool"} {
		if slices.Contains(askNames, forbidden) || slices.Contains(askMCP, forbidden) {
			t.Fatalf("ask tools include %s: builtin=%v mcp=%v", forbidden, askNames, askMCP)
		}
	}
	if !skillsMounted(snap) {
		t.Fatal("ask must mount skills when the catalog has some")
	}

	_, agentNames, agentMCP := collectActiveTools(tools, deps, snap, ModeAgent)
	wantAgent := []string{
		tool.UpsertPlan, tool.RunSSHCommand, tool.ReadTerminal,
		tool.ReadLocalFile, tool.WriteLocalFile, tool.ListLocalDirectory, tool.WebSearch,
	}
	if !sameNames(agentNames, wantAgent) {
		t.Fatalf("agent tools = %v, want %v", agentNames, wantAgent)
	}
	if !sameNames(agentMCP, []string{"mcp_remote", "srv_mutate", "bad_tool"}) {
		t.Fatalf("agent mcp = %v", agentMCP)
	}

	_, emptyNames, emptyMCP := collectActiveTools(tools, deps, snap, "")
	if !sameNames(emptyNames, wantAsk) || !sameNames(emptyMCP, []string{"mcp_remote"}) {
		t.Fatalf("empty mode tools = %v mcp = %v, want ask set", emptyNames, emptyMCP)
	}
}

func TestCollectActiveToolsAskOmitsDisabledReads(t *testing.T) {
	_, names, mcp := collectActiveTools(toolSet(), tool.Deps{}, snapWithMCPAndSkill(), ModeAsk)
	if len(names) != 0 {
		t.Fatalf("ask with nothing enabled builtins = %v", names)
	}
	if !sameNames(mcp, []string{"mcp_remote"}) {
		t.Fatalf("ask still mounts unhinted MCP = %v", mcp)
	}
}

func TestAskMountsSkillsMiddleware(t *testing.T) {
	e := &AIEngine{}
	snap := CatalogSnapshot{}
	mounted := mountNameSet([]string{tool.ReadLocalFile}, nil, snap)
	mw, cleanup, err := e.buildRunMiddleware(snap, "", 0, nil, ModeAsk, mounted)
	if err != nil {
		t.Fatalf("ask middleware: %v", err)
	}
	if cleanup != nil {
		t.Fatal("ask without skills must not create a skills overlay")
	}
	if len(mw) != 3 {
		t.Fatalf("ask middleware count = %d, want stream + mode gate + approval", len(mw))
	}
	if _, ok := mw[1].(modeToolGate); !ok {
		t.Fatalf("ask middleware[1] = %T, want modeToolGate", mw[1])
	}

	snapSkills := snapWithMCPAndSkill()
	if _, _, err := e.buildRunMiddleware(snapSkills, "", 0, nil, ModeAsk, nil); err == nil {
		t.Fatal("ask with skills and an empty data dir should try to mount skills")
	}
	if _, _, err := e.buildRunMiddleware(snapSkills, "", 0, nil, ModeAgent, nil); err == nil {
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
