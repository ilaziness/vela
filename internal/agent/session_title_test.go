package agent

import (
	"strings"
	"testing"
)

func TestTruncateSessionTitle(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", NewSessionTitleID},
		{"  ", NewSessionTitleID},
		{"hello", "hello"},
		{"abcdefghijklmnopqrstuvwxyz", "abcdefghijklmnopqrst"}, // 20 runes
		{"一二三四五六七八九十十一十二十三十四十五", "一二三四五六七八九十十一十二十三十四十五"}, // 20 CJK
		{"一二三四五六七八九十十一十二十三十四十五超长", "一二三四五六七八九十十一十二十三十四十五"},
	}
	for _, tc := range cases {
		got := truncateSessionTitle(tc.in)
		if got != tc.want {
			t.Fatalf("truncateSessionTitle(%q)=%q want %q (len=%d)", tc.in, got, tc.want, len([]rune(got)))
		}
	}
	long := strings.Repeat("a", 50)
	if got := truncateSessionTitle(long); len([]rune(got)) != truncatedSessionTitleRunes {
		t.Fatalf("len=%d", len([]rune(got)))
	}
}
