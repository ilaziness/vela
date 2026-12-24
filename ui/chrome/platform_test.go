package chrome

import (
	"os"
	"runtime"
	"testing"
)

func TestResolveStyle(t *testing.T) {
	noEnv := func(string) string { return "" }

	cases := []struct {
		name   string
		goos   string
		env    map[string]string
		expect style
	}{
		{name: "windows", goos: "windows", expect: styleWindows},
		{name: "darwin", goos: "darwin", expect: styleDarwin},
		{name: "linux no env", goos: "linux", expect: styleLinuxGeneric},
		{name: "gnome", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "GNOME"}, expect: styleGNOME},
		{name: "ubuntu gnome list", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "ubuntu:GNOME"}, expect: styleGNOME},
		{name: "kde", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "KDE"}, expect: styleKDE},
		{name: "plasma session", goos: "linux", env: map[string]string{"DESKTOP_SESSION": "/usr/share/xsessions/plasma"}, expect: styleKDE},
		{name: "xfce", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "XFCE"}, expect: styleXFCE},
		{name: "xfce session", goos: "linux", env: map[string]string{"XDG_SESSION_DESKTOP": "xfce4"}, expect: styleXFCE},
		{name: "cinnamon", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "X-Cinnamon"}, expect: styleCinnamon},
		{name: "cinnamon session", goos: "linux", env: map[string]string{"DESKTOP_SESSION": "cinnamon"}, expect: styleCinnamon},
		{name: "case insensitive", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "Kde-Plasma"}, expect: styleKDE},
		{name: "unknown desktop", goos: "linux", env: map[string]string{"XDG_CURRENT_DESKTOP": "MATE"}, expect: styleLinuxGeneric},
		{name: "falls through unknown current", goos: "linux", env: map[string]string{
			"XDG_CURRENT_DESKTOP": "MATE",
			"XDG_SESSION_DESKTOP": "xfce",
		}, expect: styleXFCE},
		{name: "current desktop wins", goos: "linux", env: map[string]string{
			"XDG_CURRENT_DESKTOP": "KDE",
			"DESKTOP_SESSION":     "gnome",
		}, expect: styleKDE},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getenv := noEnv
			if tc.env != nil {
				getenv = func(k string) string { return tc.env[k] }
			}
			if got := resolveStyle(tc.goos, getenv); got != tc.expect {
				t.Fatalf("resolveStyle(%q)=%v want %v", tc.goos, got, tc.expect)
			}
		})
	}
}

func TestCurrentStyleMatchesHost(t *testing.T) {
	// currentStyle is the cached startup resolution; it must agree with a
	// fresh resolve on this host.
	if got, want := currentStyle(), resolveStyle(runtime.GOOS, os.Getenv); got != want {
		t.Fatalf("currentStyle()=%v want %v", got, want)
	}
}
