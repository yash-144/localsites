package localsites

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func projectCommand(p Project) *exec.Cmd {
	cmd := exec.Command("/bin/sh", "-c", p.Command)
	cmd.Dir = p.Folder
	cmd.Env = append(os.Environ(), "PATH="+searchPath())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// adopt runs once a project's process exists. Its process group already covers its children.
func adopt(*exec.Cmd) error { return nil }

// portFree reports whether a failed connection means nothing is listening.
func portFree(err error) bool { return errors.Is(err, syscall.ECONNREFUSED) }

func noIPv6(err error) bool {
	return errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL)
}

func portTaken(err error) bool { return errors.Is(err, syscall.EADDRINUSE) }

var shellPath struct {
	sync.Mutex
	value string
	busy  bool
}

// searchPath is the PATH the developer's terminal would use. Finder and login
// items start apps with a bare one that has no npm, pnpm or bun on it.
func searchPath() string {
	shellPath.Lock()
	defer shellPath.Unlock()
	if shellPath.value == "" {
		shellPath.value = readShellPath()
	} else if !shellPath.busy {
		// Tools installed since the last start show up on the next one.
		shellPath.busy = true
		go func() {
			next := readShellPath()
			shellPath.Lock()
			shellPath.value, shellPath.busy = next, false
			shellPath.Unlock()
		}()
	}
	return shellPath.value
}

func readShellPath() string {
	current := os.Getenv("PATH")
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	// Interactive and login, because people set PATH in either kind of startup file.
	cmd := exec.CommandContext(ctx, shell, "-ilc", `/usr/bin/printf '\n__local_sites__%s__local_sites__\n' "$(/usr/bin/printenv PATH)"`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = time.Second
	output, _ := cmd.Output()
	if parts := strings.Split(string(output), "__local_sites__"); len(parts) >= 3 && parts[1] != "" {
		return parts[1]
	}
	return current
}

// detached is a command that outlives the process that starts it.
func detached(path string, args ...string) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

func processGroupAlive(pid int) bool {
	err := syscall.Kill(-pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func signalGroup(pid int, force bool) error {
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGKILL
	}
	err := syscall.Kill(-pid, signal)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// askToStop sends the launcher holding this data folder the same signal as
// pressing Ctrl+C, after checking that it really is a launcher.
func askToStop() {
	dir, err := DataDir()
	if err != nil {
		return
	}
	output, _ := exec.Command("/usr/sbin/lsof", "-t", filepath.Join(dir, "launcher.lock")).Output()
	for _, line := range strings.Fields(string(output)) {
		pid, err := strconv.Atoi(line)
		if err != nil || pid == os.Getpid() {
			continue
		}
		command, _ := exec.Command("/bin/ps", "-p", line, "-o", "args=").Output()
		if strings.HasSuffix(strings.TrimSpace(string(command)), "localsites serve") {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
}

func lockInstance(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, ErrRunning
	}
	return file, nil
}
