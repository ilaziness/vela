package docker

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// TruncatedSuffix is appended by ssh.Manager.Exec when output is cut.
// Callers must treat any output ending with this marker as unusable.
const TruncatedSuffix = "\n…[truncated]"

var (
	// containerIDRe accepts short/long hex IDs and Docker name chars.
	containerIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	// imageRefRe allows registry/repo:tag and digests-ish refs.
	imageRefRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]*$`)
)

// ErrTruncated means remote output was cut by the Exec maxOut cap.
var ErrTruncated = fmt.Errorf("docker: remote output truncated")

// CheckTruncated returns ErrTruncated when out ends with the Exec marker.
func CheckTruncated(out string) error {
	if strings.HasSuffix(out, TruncatedSuffix) {
		return ErrTruncated
	}
	return nil
}

// ValidateRuntime rejects anything other than docker/podman.
func ValidateRuntime(r Runtime) error {
	switch r {
	case RuntimeDocker, RuntimePodman:
		return nil
	default:
		return fmt.Errorf("docker: unsupported runtime %q", r)
	}
}

// ValidateContainerID rejects empty, shell-meta, or odd container ids/names.
func ValidateContainerID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("docker: empty container id")
	}
	if len(id) > 128 {
		return fmt.Errorf("docker: container id too long")
	}
	if containsShellMeta(id) {
		return fmt.Errorf("docker: invalid container id")
	}
	if !containerIDRe.MatchString(id) {
		return fmt.Errorf("docker: invalid container id")
	}
	return nil
}

// ValidateImageRef rejects empty or unsafe image references.
func ValidateImageRef(ref string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return fmt.Errorf("docker: empty image ref")
	}
	if len(ref) > 256 {
		return fmt.Errorf("docker: image ref too long")
	}
	if containsShellMeta(ref) {
		return fmt.Errorf("docker: invalid image ref")
	}
	if !imageRefRe.MatchString(ref) {
		return fmt.Errorf("docker: invalid image ref")
	}
	return nil
}

func containsShellMeta(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			return true
		}
		switch r {
		case '\'', '"', '`', '$', ';', '|', '&', '<', '>', '(', ')', '{', '}',
			'\\', '\n', '\r', '\t', '!':
			return true
		}
	}
	return false
}
