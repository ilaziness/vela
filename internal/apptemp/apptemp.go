// Package apptemp owns Vela's private temp directory tree inside the
// system temp dir. It is meant for long-lived temporary downloads whose
// copies must survive until the app exits: SFTP edit copies opened in an
// external editor, and update packages handed to the updater helper.
// One cleanup on exit leaves nothing behind.
package apptemp

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/applog"
)

const (
	// rootName is the app-scoped directory under the system temp dir.
	rootName = "Vela"
	// runPrefix names the per-process subdirectory: run-<pid>. Keeping
	// one per process means two running instances never delete each
	// other's files on exit.
	runPrefix = "run-"
	// staleAge bounds how long unknown leftovers survive after a crash.
	staleAge = 24 * time.Hour
)

// Root returns the fixed app temp root inside the system temp dir.
func Root() string {
	return filepath.Join(os.TempDir(), rootName)
}

// EnsureRoot creates the app temp root when missing.
func EnsureRoot() (string, error) {
	root := Root()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	return root, nil
}

// Dir returns this process' private temp dir, creating it on first use.
func Dir() (string, error) {
	root, err := EnsureRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, runDirName())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// Path returns this process' private temp dir WITHOUT creating it.
// Cleanup paths use it so removing a tree never materialises an empty one.
func Path() string {
	return filepath.Join(Root(), runDirName())
}

// Cleanup removes this process' temp dir. The root itself goes away only
// when nothing else still lives in it (another instance, an in-flight
// update download); a non-empty root is expected and ignored.
func Cleanup() error {
	err := os.RemoveAll(Path())
	if rmErr := os.Remove(Root()); rmErr != nil && !os.IsNotExist(rmErr) && !isDirNotEmpty(rmErr) {
		applog.L().Warn("remove app temp root failed", zap.String("path", Root()), zap.Error(rmErr))
	}
	return err
}

// CleanupStale removes leftovers of runs that are gone: per-process dirs
// whose pid no longer exists, plus other entries untouched for staleAge.
// It runs once at startup and never touches a live process' dir.
func CleanupStale() {
	root := Root()
	entries, err := os.ReadDir(root)
	if err != nil {
		if !os.IsNotExist(err) {
			applog.L().Warn("read app temp root failed", zap.String("path", root), zap.Error(err))
		}
		return
	}
	self := runDirName()
	cutoff := time.Now().Add(-staleAge)
	for _, entry := range entries {
		name := entry.Name()
		if name == self {
			continue
		}
		path := filepath.Join(root, name)
		if pid, ok := runPID(name); ok {
			if processAlive(pid) {
				continue
			}
			removeStale(path)
			continue
		}
		if info, err := entry.Info(); err == nil && info.ModTime().Before(cutoff) {
			removeStale(path)
		} else if err != nil {
			applog.L().Warn("stat stale app temp entry failed", zap.String("path", path), zap.Error(err))
		}
	}
}

func runDirName() string {
	return runPrefix + strconv.Itoa(os.Getpid())
}

// runPID parses "run-<pid>" names, reporting false for other entries.
func runPID(name string) (int, bool) {
	if !strings.HasPrefix(name, runPrefix) {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimPrefix(name, runPrefix))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

func removeStale(path string) {
	if err := os.RemoveAll(path); err != nil {
		applog.L().Warn("remove stale app temp failed", zap.String("path", path), zap.Error(err))
	}
}
