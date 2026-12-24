//go:build windows

package apptemp

import (
	"errors"
	"syscall"
)

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259 // STILL_ACTIVE
)

// processAlive reports whether pid still names a running process.
// PROCESS_QUERY_LIMITED_INFORMATION keeps protected processes visible;
// ERROR_ACCESS_DENIED is treated as alive so another user's instance is
// never mistaken for a dead one.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer func() { _ = syscall.CloseHandle(h) }()
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	return code == stillActive
}

// isDirNotEmpty reports whether err means the directory still has entries.
func isDirNotEmpty(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == syscall.ERROR_DIR_NOT_EMPTY
}
