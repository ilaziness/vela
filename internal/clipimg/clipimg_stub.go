//go:build !windows && !darwin && !linux

package clipimg

import "fmt"

func platformHasImage() bool { return false }

func platformReadImage() ([]byte, string, error) {
	return nil, "", fmt.Errorf("clipboard image unsupported on this platform")
}
