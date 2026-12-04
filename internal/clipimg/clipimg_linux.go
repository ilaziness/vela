//go:build linux

package clipimg

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func platformHasImage() bool {
	if out, err := exec.Command("wl-paste", "-l").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "image/") {
				return true
			}
		}
	}
	if out, err := exec.Command("xclip", "-selection", "clipboard", "-t", "TARGETS", "-o").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			t := strings.TrimSpace(line)
			if t == "image/png" || t == "image/jpeg" || t == "image/webp" || t == "image/gif" {
				return true
			}
		}
	}
	return false
}

var linuxImageMIMEs = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

func platformReadImage() ([]byte, string, error) {
	for _, mime := range linuxImageMIMEs {
		if data, err := readWaylandMIME(mime); err == nil {
			return ensureAllowedImage(data, mime)
		}
	}
	for _, mime := range linuxImageMIMEs {
		if data, err := readXclipMIME(mime); err == nil {
			return ensureAllowedImage(data, mime)
		}
	}
	return nil, "", fmt.Errorf("no image on clipboard")
}

func readWaylandMIME(mime string) ([]byte, error) {
	cmd := exec.Command("wl-paste", "-t", mime, "-n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("wl-paste: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("wl-paste: empty")
	}
	return stdout.Bytes(), nil
}

func readXclipMIME(mime string) ([]byte, error) {
	cmd := exec.Command("xclip", "-selection", "clipboard", "-t", mime, "-o")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("xclip: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("xclip: empty")
	}
	return stdout.Bytes(), nil
}
