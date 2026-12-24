//go:build !windows

package apptemp

import (
	"errors"
	"syscall"
)

// processAlive reports whether pid still names a running process. Signal 0
// only performs the permission/existence check.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// isDirNotEmpty reports whether err means the directory still has entries.
func isDirNotEmpty(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == syscall.ENOTEMPTY
}
