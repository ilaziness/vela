package ai

import "testing"

func TestAskAllowsTool(t *testing.T) {
	t.Parallel()
	allow := []string{
		"read_local_file", "list_local_directory", "web_search", "read_terminal",
		"run_ssh_command", "use_skill", "some_mcp_tool",
	}
	for _, name := range allow {
		if !AskAllowsTool(name, CatalogSnapshot{}) {
			t.Fatalf("AskAllowsTool(%q) = false, want true", name)
		}
	}
	deny := []string{"write_local_file", "upsert_plan", ""}
	for _, name := range deny {
		if AskAllowsTool(name, CatalogSnapshot{}) {
			t.Fatalf("AskAllowsTool(%q) = true, want false", name)
		}
	}
	snap := CatalogSnapshot{MCPAskDenied: map[string]struct{}{"srv_write": {}}}
	if AskAllowsTool("srv_write", snap) {
		t.Fatal("AskAllowsTool must deny MCPAskDenied tools")
	}
	if !AskAllowsTool("srv_read", snap) {
		t.Fatal("AskAllowsTool must allow MCP tools not in MCPAskDenied")
	}
	// Failed-server style deny must not lock builtins even if names share a prefix.
	prefixTrap := CatalogSnapshot{MCPAskDenied: map[string]struct{}{"read_something": {}}}
	if !AskAllowsTool("read_local_file", prefixTrap) {
		t.Fatal("builtin read_local_file must stay allowed")
	}
	if !AskAllowsTool("run_ssh_command", prefixTrap) {
		t.Fatal("builtin run_ssh_command must stay allowed")
	}
}

func TestAskAllowsMCP(t *testing.T) {
	t.Parallel()
	snap := CatalogSnapshot{MCPAskDenied: map[string]struct{}{"a_write": {}}}
	if AskAllowsMCP("a_write", snap) {
		t.Fatal("want deny for denied MCP tool")
	}
	if !AskAllowsMCP("a_read", snap) {
		t.Fatal("want allow when not denied")
	}
	if !AskAllowsMCP("a_write", CatalogSnapshot{}) {
		t.Fatal("empty snapshot must allow (no deny recorded)")
	}
}

func TestMCPNamespacedToolName(t *testing.T) {
	t.Parallel()
	if got := mcpNamespacedToolName("demo", "list"); got != "demo_list" {
		t.Fatalf("got %q", got)
	}
}

func TestMergeStringSet(t *testing.T) {
	t.Parallel()
	a := mergeStringSet(nil, map[string]struct{}{"x": {}})
	a = mergeStringSet(a, map[string]struct{}{"y": {}})
	if len(a) != 2 || a["x"] != struct{}{} || a["y"] != struct{}{} {
		t.Fatalf("merge = %#v", a)
	}
}

func TestNormalizeModeDefaultsAsk(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", ModeAsk},
		{"   ", ModeAsk},
		{"ask", ModeAsk},
		{"ASK", ModeAsk},
		{"Ask", ModeAsk},
		{"agent", ModeAgent},
		{"AGENT", ModeAgent},
		{"Agent", ModeAgent},
		{"nope", ModeAsk},
		{"read-only", ModeAsk},
	}
	for _, tc := range cases {
		if got := NormalizeMode(tc.in); got != tc.want {
			t.Fatalf("NormalizeMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
