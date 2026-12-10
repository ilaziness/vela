package docker

import (
	"fmt"
	"strings"
)

// ProbeScript lists every available CLI (docker and/or podman) as a
// space-separated line, or "none". Order is always docker then podman.
// Does not check whether the daemon is up. Wrapped in sh -c so a
// non-POSIX login shell (fish, tcsh) still runs it.
var ProbeScript = shCmd(`d=0; p=0; command -v docker >/dev/null 2>&1 && d=1; command -v podman >/dev/null 2>&1 && p=1; if [ "$d" = 1 ] && [ "$p" = 1 ]; then echo "docker podman"; elif [ "$d" = 1 ]; then echo docker; elif [ "$p" = 1 ]; then echo podman; else echo none; fi`)

// containerTSVFormat is shared by docker and podman Go templates.
const containerTSVFormat = `{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}`

// imageTSVFormat is shared by docker and podman Go templates.
const imageTSVFormat = `{{.ID}}\t{{.Repository}}\t{{.Tag}}\t{{.Size}}`

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shCmd(inner string) string {
	return "sh -c " + shellQuote(inner)
}

func bin(r Runtime) (string, error) {
	if err := ValidateRuntime(r); err != nil {
		return "", err
	}
	return string(r), nil
}

// CmdListContainers builds `ps -a` with the shared TSV template.
func CmdListContainers(r Runtime) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s ps -a --format %s", b, shellQuote(containerTSVFormat))
	return shCmd(inner), nil
}

// CmdListImages builds `images` with the shared TSV template.
func CmdListImages(r Runtime) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s images --format %s", b, shellQuote(imageTSVFormat))
	return shCmd(inner), nil
}

// CmdInspect builds a JSON inspect for one container id.
func CmdInspect(r Runtime, id string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateContainerID(id); err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s inspect %s", b, shellQuote(id))
	return shCmd(inner), nil
}

// CmdStart / CmdStop / CmdRestart / CmdRemove operate on a container id.
func CmdStart(r Runtime, id string) (string, error) {
	return containerAction(r, "start", id)
}

func CmdStop(r Runtime, id string) (string, error) {
	return containerAction(r, "stop", id)
}

func CmdRestart(r Runtime, id string) (string, error) {
	return containerAction(r, "restart", id)
}

func CmdRemove(r Runtime, id string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateContainerID(id); err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s rm -f %s", b, shellQuote(id))
	return shCmd(inner), nil
}

func containerAction(r Runtime, action, id string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateContainerID(id); err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s %s %s", b, action, shellQuote(id))
	return shCmd(inner), nil
}

// CmdPull pulls an image by reference.
func CmdPull(r Runtime, ref string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateImageRef(ref); err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s pull %s", b, shellQuote(ref))
	return shCmd(inner), nil
}

// CmdRmi removes one image by ref or id.
func CmdRmi(r Runtime, ref string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateImageRef(ref); err != nil {
		return "", err
	}
	// No -f: refuse when a container still references the image.
	inner := fmt.Sprintf("%s rmi %s", b, shellQuote(ref))
	return shCmd(inner), nil
}

// CmdImagePrune removes dangling images without prompting.
func CmdImagePrune(r Runtime) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	inner := fmt.Sprintf("%s image prune -f", b)
	return shCmd(inner), nil
}

// CmdLogsFollow is the PTY command for following container logs.
func CmdLogsFollow(r Runtime, id string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateContainerID(id); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s logs -f --tail 200 %s", b, shellQuote(id)), nil
}

// CmdExecShell is the PTY command for an interactive shell in the container.
func CmdExecShell(r Runtime, id string) (string, error) {
	b, err := bin(r)
	if err != nil {
		return "", err
	}
	if err := ValidateContainerID(id); err != nil {
		return "", err
	}
	// Prefer bash when present; otherwise fall back to sh.
	inner := "command -v bash >/dev/null 2>&1 && exec bash || exec sh"
	return fmt.Sprintf("%s exec -it %s sh -c %s", b, shellQuote(id), shellQuote(inner)), nil
}

// ParseRuntimes maps probe stdout to the available CLIs (docker before
// podman). Unknown tokens are ignored; an empty/"none" result yields nil.
func ParseRuntimes(out string) []Runtime {
	line := strings.TrimSpace(out)
	if line == "" || line == "none" {
		return nil
	}
	seen := map[Runtime]bool{}
	var list []Runtime
	for _, tok := range strings.Fields(line) {
		var r Runtime
		switch tok {
		case "docker":
			r = RuntimeDocker
		case "podman":
			r = RuntimePodman
		default:
			continue
		}
		if seen[r] {
			continue
		}
		seen[r] = true
		list = append(list, r)
	}
	// Stable preference: docker, then podman.
	ordered := make([]Runtime, 0, len(list))
	if seen[RuntimeDocker] {
		ordered = append(ordered, RuntimeDocker)
	}
	if seen[RuntimePodman] {
		ordered = append(ordered, RuntimePodman)
	}
	return ordered
}

// PreferRuntime picks the active CLI: keep current when still available,
// otherwise the first probed runtime (docker preferred).
func PreferRuntime(available []Runtime, current Runtime) Runtime {
	for _, r := range available {
		if r == current {
			return current
		}
	}
	if len(available) == 0 {
		return RuntimeNone
	}
	return available[0]
}
