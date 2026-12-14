package ai

import "testing"

func TestAskAllowsTool(t *testing.T) {
	t.Parallel()
	allow := []string{"read_local_file", "list_local_directory", "web_search", "read_terminal"}
	for _, name := range allow {
		if !AskAllowsTool(name) {
			t.Fatalf("AskAllowsTool(%q) = false, want true", name)
		}
	}
	deny := []string{"write_local_file", "run_ssh_command", "upsert_plan", "some_mcp_tool", ""}
	for _, name := range deny {
		if AskAllowsTool(name) {
			t.Fatalf("AskAllowsTool(%q) = true, want false", name)
		}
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
