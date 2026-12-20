package localsites

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrRunning means another launcher already holds this data folder.
var ErrRunning = errors.New("Local Sites is already running")

// Detached returns a command that keeps running after its parent exits.
func Detached(path string, args ...string) *exec.Cmd { return detached(path, args...) }

// WaitForExit returns once no launcher holds the instance lock.
func WaitForExit(timeout time.Duration) error {
	dir, err := DataDir()
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(timeout); ; time.Sleep(100 * time.Millisecond) {
		lock, err := lockInstance(filepath.Join(dir, "launcher.lock"))
		if err == nil {
			return lock.Close()
		}
		if time.Now().After(deadline) {
			return err
		}
	}
}

// Forget deletes the project list and logs. Project folders are never touched.
// It names its own files, because the data folder can be set to any folder.
func Forget() error {
	dir, err := DataDir()
	if err != nil {
		return err
	}
	for _, pattern := range []string{"projects.sqlite*", "project-*.log", "launcher.lock", "launcher.sock", appearanceFile} {
		paths, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, path := range paths {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	_ = os.Remove(dir) // only succeeds when nothing else is in it
	return nil
}
