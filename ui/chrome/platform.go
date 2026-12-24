package chrome

import (
	"os"
	"runtime"
	"strings"
)

// style selects which caption drawing PlaceInRow uses.
type style int

const (
	styleWindows style = iota
	styleDarwin
	styleGNOME
	styleKDE
	styleXFCE
	styleCinnamon
	styleLinuxGeneric
)

// detectedStyle is resolved once at startup: runtime.GOOS does not change,
// and desktop environment variables are fixed for the process lifetime.
var detectedStyle = resolveStyle(runtime.GOOS, os.Getenv)

// currentStyle returns the caption style for this process.
func currentStyle() style {
	return detectedStyle
}

// resolveStyle maps GOOS (and, on Linux, the desktop environment
// environment variables) to a caption style. Non-desktop GOOS falls back
// to Windows so the trailing PlaceInRow path stays defined; Linux without
// a recognized desktop uses the generic Win11-like glyph fallback.
func resolveStyle(goos string, getenv func(string) string) style {
	switch goos {
	case "darwin":
		return styleDarwin
	case "linux":
		return resolveLinuxStyle(getenv)
	default:
		return styleWindows
	}
}

// desktopEnvKeys is the detection order used by the freedesktop sessions:
// XDG_CURRENT_DESKTOP is the most specific, DESKTOP_SESSION the last resort.
var desktopEnvKeys = []string{"XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP", "DESKTOP_SESSION"}

// resolveLinuxStyle picks a Linux caption look from the desktop session
// environment. Values may be colon-separated lists (e.g. "ubuntu:GNOME"),
// so matching is case-insensitive keyword matching over each value. The
// first recognized desktop wins; an unrecognized desktop falls back to the
// generic Linux look rather than Windows' own metrics.
func resolveLinuxStyle(getenv func(string) string) style {
	for _, key := range desktopEnvKeys {
		if s, ok := styleForDesktopValue(getenv(key)); ok {
			return s
		}
	}
	return styleLinuxGeneric
}

func styleForDesktopValue(raw string) (style, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return 0, false
	}
	for _, token := range strings.FieldsFunc(v, func(r rune) bool {
		return r == ':' || r == ';' || r == ','
	}) {
		switch {
		case strings.Contains(token, "gnome"):
			return styleGNOME, true
		case strings.Contains(token, "kde"), strings.Contains(token, "plasma"):
			return styleKDE, true
		case strings.Contains(token, "xfce"):
			return styleXFCE, true
		case strings.Contains(token, "cinnamon"):
			return styleCinnamon, true
		}
	}
	return 0, false
}
