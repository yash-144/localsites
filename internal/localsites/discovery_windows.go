package localsites

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func systemDevListeners(ctx context.Context) ([]devListener, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	netstat := exec.CommandContext(ctx, filepath.Join(system, "netstat.exe"), "-ano")
	netstat.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	output, err := netstat.Output()
	if err != nil {
		return nil, err
	}
	var listeners []devListener
	pids := make(map[int]bool)
	for line := range strings.SplitSeq(string(output), "\n") {
		fields := strings.Fields(line)
		// Listening sockets have a zero remote port. The state name is localized.
		if len(fields) != 5 || fields[0] != "TCP" || !strings.HasSuffix(fields[2], ":0") {
			continue
		}
		host, port, err := net.SplitHostPort(fields[1])
		pid, pidErr := strconv.Atoi(fields[4])
		if err != nil || pidErr != nil || pid <= 0 {
			continue
		}
		if address := loopbackAddress(host, port, strings.Contains(host, ":")); address != "" {
			listeners = append(listeners, devListener{pid: pid, address: address})
			pids[pid] = true
		}
	}
	if len(pids) == 0 {
		return nil, nil
	}
	filters := make([]string, 0, len(pids))
	for pid := range pids {
		filters = append(filters, "ProcessId = "+strconv.Itoa(pid))
	}
	command := `[Console]::OutputEncoding = [Text.Encoding]::UTF8; $processes = @(Get-CimInstance Win32_Process -ErrorAction Stop -Filter '` +
		strings.Join(filters, " OR ") + `' | Select-Object ProcessId, Name, CommandLine); ConvertTo-Json -InputObject $processes -Compress`
	powershell := exec.CommandContext(ctx, filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", command)
	powershell.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	output, err = powershell.Output()
	if err != nil {
		return nil, err
	}
	var processes []struct {
		ProcessID   int
		Name        string
		CommandLine string
	}
	if err := json.Unmarshal(output, &processes); err != nil {
		return nil, err
	}
	byPID := make(map[int]devListener)
	for _, process := range processes {
		if devProcess.MatchString(process.Name) && process.CommandLine != "" {
			byPID[process.ProcessID] = devListener{
				process: strings.TrimSuffix(strings.ToLower(process.Name), ".exe"),
				folder:  windowsProjectFolder(process.CommandLine),
			}
		}
	}
	found := listeners[:0]
	for _, listener := range listeners {
		if process, ok := byPID[listener.pid]; ok {
			listener.process, listener.folder = process.process, process.folder
			found = append(found, listener)
		}
	}
	return found, nil
}

// Many dev runners pass a fully qualified script path to their runtime.
// When they don't, leave the folder for the user to choose.
func windowsProjectFolder(command string) string {
	args, err := windows.DecomposeCommandLine(command)
	if err != nil || len(args) < 2 {
		return ""
	}
	for _, arg := range args[1:] {
		if !filepath.IsAbs(arg) {
			continue
		}
		arg = filepath.Clean(arg)
		folder := filepath.Dir(arg)
		if info, err := os.Stat(arg); err == nil && info.IsDir() {
			folder = arg
		}
		if index := strings.Index(strings.ToLower(arg), "\\node_modules\\"); index >= 0 {
			folder = arg[:index]
		}
		if folder := projectFolder(folder); folder != "" {
			return folder
		}
	}
	return ""
}
