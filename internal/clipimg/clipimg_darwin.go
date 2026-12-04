//go:build darwin

package clipimg

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func platformHasImage() bool {
	// Cheap probe: ask osascript whether PNGf is on the clipboard.
	out, err := exec.Command("osascript", "-e",
		`try
  the clipboard as «class PNGf»
  return "1"
on error
  return "0"
end try`).CombinedOutput()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "1"
}

func platformReadImage() ([]byte, string, error) {
	tmp, err := os.CreateTemp("", "vela-clip-*.png")
	if err != nil {
		return nil, "", err
	}
	path := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(path)

	script := fmt.Sprintf(`try
  set png_data to the clipboard as «class PNGf»
  set out_file to open for access POSIX file %q with write permission
  set eof out_file to 0
  write png_data to out_file
  close access out_file
on error errMsg number errNum
  try
    close access POSIX file %q
  end try
  error errMsg number errNum
end try`, path, path)
	if out, err := exec.Command("osascript", "-e", script).CombinedOutput(); err != nil {
		return nil, "", fmt.Errorf("clipboard png: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	return ensureAllowedImage(data, "image/png")
}
