package localsites

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type DevServer struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Folder  string `json:"folder,omitempty"`
	Command string `json:"command,omitempty"`
	URL     string `json:"url"`
	Review  bool   `json:"review,omitempty"`

	alternates []string
	pid        int
	started    int64
}

type devListener struct {
	pid     int
	process string
	folder  string
	address string
}

type discovery struct {
	scan     sync.Mutex
	last     atomic.Pointer[serverSnapshot]
	excluded []int
}

type serverSnapshot struct {
	started time.Time
	checked time.Time
	servers []DevServer
}

func (d *discovery) refresh(port string, force bool) ([]DevServer, error) {
	requested := time.Now()
	d.scan.Lock()
	defer d.scan.Unlock()
	if last := d.last.Load(); last != nil && (last.checked.After(requested) || !force && time.Since(last.checked) < 4*time.Second) {
		return last.servers, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	started := time.Now()
	servers, err := findDevServers(ctx, port, d.excluded)
	if err == nil {
		d.last.Store(&serverSnapshot{started: started, checked: time.Now(), servers: servers})
	}
	return servers, err
}

func (d *discovery) runningServer(p Project, since time.Time) DevServer {
	last := d.last.Load()
	if last == nil || last.started.Before(since) || time.Since(last.checked) > 12*time.Second {
		return DevServer{}
	}
	endpoint, err := projectURL(p.URL)
	if err != nil {
		return DevServer{}
	}
	for _, server := range last.servers {
		if server.Folder == "" || !sameProjectFolder(p.Folder, server.Folder) {
			continue
		}
		if endpoint.Hostname() == "localhost" && strings.HasSuffix(server.URL, ":"+endpoint.Port()) {
			return server
		}
		if address := strings.TrimSuffix(p.URL, "/"); address == server.URL || slices.Contains(server.alternates, address) {
			server.URL = address
			return server
		}
	}
	return DevServer{}
}

func sameProjectFolder(a, b string) bool {
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

var devProcess = regexp.MustCompile(`(?i)^(?:node|nodejs|bun|deno|next-server(?: \(.*\))?|pythonw?(?:[0-9.]+)?|ruby(?:[0-9.]+)?|php(?:[0-9.]+)?|uvicorn|gunicorn|flask|rails)(?:\.exe)?$`)

func loopbackAddress(host, port string, ipv6 bool) string {
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return ""
	}
	switch {
	case host == "*" && ipv6, host == "::":
		host = "::1"
	case host == "*", host == "0.0.0.0":
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return ""
	}
	return net.JoinHostPort(ip.String(), strconv.Itoa(number))
}

func findDevServers(ctx context.Context, launcherPort string, excluded []int) ([]DevServer, error) {
	listeners, err := systemDevListeners(ctx)
	if err != nil {
		return nil, err
	}
	type listenerKey struct {
		pid  int
		port string
	}
	groups := make(map[listenerKey][]devListener)
	for _, listener := range listeners {
		_, port, err := net.SplitHostPort(listener.address)
		number, _ := strconv.Atoi(port)
		_, excludedPort := slices.BinarySearch(excluded, number)
		if err == nil && port != launcherPort && !excludedPort {
			key := listenerKey{listener.pid, port}
			groups[key] = append(groups[key], listener)
		}
	}
	client := &http.Client{
		Timeout:       400 * time.Millisecond,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	work := make(chan []devListener, len(groups))
	results := make(chan DevServer, len(groups))
	for _, group := range groups {
		work <- group
	}
	close(work)
	var workers sync.WaitGroup
	for range min(8, len(groups)) {
		workers.Go(func() {
			for group := range work {
				if ctx.Err() != nil {
					return
				}
				if server := probeDevServer(ctx, client, group); server.URL != "" {
					results <- server
				}
			}
		})
	}
	workers.Wait()
	close(results)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	servers := make([]DevServer, 0, len(results))
	for server := range results {
		servers = append(servers, server)
	}
	slices.SortFunc(servers, func(a, b DevServer) int {
		if byName := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); byName != 0 {
			return byName
		}
		return strings.Compare(a.URL, b.URL)
	})
	return servers, nil
}

func probeDevServer(ctx context.Context, client *http.Client, group []devListener) DevServer {
	slices.SortFunc(group, func(a, b devListener) int { return strings.Compare(a.address, b.address) })
	first := group[0]
	server := DevServer{Name: first.process, Folder: first.folder, pid: first.pid, started: devProcessStart(first.pid)}
	seen := make(map[string]bool)
	for _, listener := range group {
		address := "http://" + listener.address
		if seen[address] {
			continue
		}
		seen[address] = true
		request, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
		if err != nil {
			continue
		}
		response, err := client.Do(request)
		if err != nil {
			continue
		}
		response.Body.Close()
		if server.URL == "" {
			server.URL = address
		} else {
			server.alternates = append(server.alternates, address)
		}
	}
	if server.URL != "" && server.Folder != "" {
		server.Name = filepath.Base(server.Folder)
		startup := Detect(server.Folder)
		server.Command = startup.Command
		if expected, err := projectURL(startup.URL); err == nil {
			server.Review = !strings.HasSuffix(server.URL, ":"+expected.Port())
		}
	}
	if server.URL != "" && server.started != 0 {
		server.ID = strconv.Itoa(server.pid) + ":" + strconv.FormatInt(server.started, 10) + ":" + server.URL
	}
	return server
}

// Walk up from the process directory to the nearest identifiable project.
func projectFolder(folder string) string {
	if !filepath.IsAbs(folder) {
		return ""
	}
	home, _ := os.UserHomeDir()
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return ""
	}
	for filepath.Dir(folder) != folder && !sameProjectFolder(folder, home) {
		for _, marker := range []string{"package.json", "deno.json", "pyproject.toml", "manage.py", "requirements.txt", "Gemfile", "composer.json", ".git"} {
			if _, err := os.Stat(filepath.Join(folder, marker)); err == nil {
				return folder
			}
		}
		folder = filepath.Dir(folder)
	}
	return ""
}
