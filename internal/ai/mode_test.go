package ai

import "testing"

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
