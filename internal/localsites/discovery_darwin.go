package localsites

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func lsofFields(ctx context.Context, args ...string) ([]string, error) {
	output, err := exec.CommandContext(ctx, "/usr/sbin/lsof", args...).Output()
	if err != nil {
		var exited *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exited) || exited.ExitCode() != 1 {
			return nil, err
		}
		// lsof returns 1 when no files match or some processes exit mid-scan.
	}
	return strings.Split(string(output), "\x00"), nil
}

func systemDevListeners(ctx context.Context) ([]devListener, error) {
	fields, err := lsofFields(ctx, "-nP", "-a", "-iTCP", "-sTCP:LISTEN", "-F0pctn")
	if err != nil {
		return nil, err
	}
	var listeners []devListener
	pids := make(map[int]string)
	var pid int
	var process string
	var ipv6 bool
	for _, raw := range fields {
		field := strings.TrimLeft(raw, "\n")
		if field == "" {
			continue
		}
		switch field[0] {
		case 'p':
			pid, _ = strconv.Atoi(field[1:])
			process = ""
		case 'c':
			process = field[1:]
		case 't':
			ipv6 = field[1:] == "IPv6"
		case 'n':
			if pid <= 0 || !devProcess.MatchString(process) {
				continue
			}
			host, port, err := net.SplitHostPort(field[1:])
			if err != nil {
				continue
			}
			if address := loopbackAddress(host, port, ipv6); address != "" {
				listeners = append(listeners, devListener{pid: pid, process: process, address: address})
				pids[pid] = strconv.Itoa(pid)
			}
		}
	}
	if len(pids) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(pids))
	for _, id := range pids {
		ids = append(ids, id)
	}
	fields, err = lsofFields(ctx, "-a", "-p", strings.Join(ids, ","), "-d", "cwd", "-F0pn")
	if err != nil {
		return nil, err
	}
	directories := make(map[int]string)
	for _, raw := range fields {
		field := strings.TrimLeft(raw, "\n")
		if strings.HasPrefix(field, "p") {
			pid, _ = strconv.Atoi(field[1:])
		} else if folder, ok := strings.CutPrefix(field, "n"); ok && filepath.Dir(folder) != folder {
			directories[pid] = folder
		}
	}
	found := listeners[:0]
	for _, listener := range listeners {
		if folder := directories[listener.pid]; folder != "" {
			listener.folder = projectFolder(folder)
			found = append(found, listener)
		}
	}
	return found, nil
}
