package chrome

import "runtime"

// style selects which caption drawing PlaceInRow uses.
type style int

const (
	styleWindows style = iota
	styleDarwin
	styleLinux
)

// currentStyle maps GOOS to a caption style. Non-desktop GOOS falls
// back to Windows so the trailing PlaceInRow path stays defined.
func currentStyle() style {
	switch runtime.GOOS {
	case "darwin":
		return styleDarwin
	case "linux":
		return styleLinux
	default:
		return styleWindows
	}
}
