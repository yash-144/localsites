package localsites

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	"localsites/internal/routing"
)

type Launcher struct {
	db        *sql.DB
	dir       string
	suffix    string
	port      string
	mu        sync.Mutex
	runs      map[int64]*run
	lastExit  map[int64]time.Time
	closed    bool
	discovery discovery
}

type run struct {
	cmd     *exec.Cmd
	exited  chan struct{}
	url     string
	state   string
	message string
}

func newLauncher(dir, suffix, port string) (*Launcher, error) {
	db, err := openRegistry(dir)
	if err != nil {
		return nil, err
	}
	excluded, err := readExcludedPorts(db)
	if err != nil {
		db.Close()
		return nil, err
	}
	l := &Launcher{db: db, dir: dir, suffix: suffix, port: port, runs: make(map[int64]*run), lastExit: make(map[int64]time.Time)}
	l.discovery.excluded = excluded
	return l, nil
}

func (l *Launcher) setExcludedPorts(ports []int) ([]int, error) {
	ports = append([]int{}, ports...)
	slices.Sort(ports)
	ports = slices.Compact(ports)
	if len(ports) > 0 && (ports[0] < 1 || ports[len(ports)-1] > 65535) {
		return nil, errors.New("Enter port numbers from 1 to 65535")
	}
	l.discovery.scan.Lock()
	defer l.discovery.scan.Unlock()
	if err := saveExcludedPorts(l.db, ports); err != nil {
		return nil, err
	}
	l.discovery.excluded = ports
	l.discovery.last.Store(nil)
	return ports, nil
}

func (l *Launcher) address(slug string) string {
	if l.suffix == "localhost" && l.port == strconv.Itoa(routing.ProjectPort) && routing.Available() {
		return "http://" + slug + "." + routing.Domain
	}
	address := "http://" + slug + "." + l.suffix
	if l.port != "80" {
		address += ":" + l.port
	}
	return address
}

func (l *Launcher) site(p Project) Site {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := Site{Project: p, Address: l.address(p.Slug), State: "stopped"}
	r := l.runs[p.ID]
	if r == nil || r.cmd == nil && r.state != "stopping" {
		if server := l.discovery.runningServer(p, l.lastExit[p.ID]); server.URL != "" {
			s.State, s.External, s.ExternalID = "running", true, server.ID
			return s
		}
	}
	if r != nil {
		s.State = r.state
		s.Message = r.message
		if r.state == "starting" || r.state == "running" {
			s.URL = r.url
		}
	} else if info, err := os.Stat(p.Folder); err != nil || !info.IsDir() {
		s.State = "missing"
		s.Message = "The project folder could not be found."
	}
	return s
}

func (l *Launcher) list() ([]Site, error) {
	rows, err := l.db.Query("SELECT " + projectColumns + " FROM projects ORDER BY name")
	if err != nil {
		return nil, err
	}
	var projects []Project
	for rows.Next() {
		p, err := readProject(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		projects = append(projects, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sites := make([]Site, 0, len(projects))
	for _, p := range projects {
		sites = append(sites, l.site(p))
	}
	return sites, nil
}

func (l *Launcher) updateStartup(id int64, next StartupSettings) (Project, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", id))
	if err != nil {
		return p, err
	}
	if r := l.runs[id]; r != nil && (r.state == "stopping" || r.cmd != nil && processGroupAlive(r.cmd.Process.Pid)) {
		return p, errors.New("Stop the project before changing its startup settings")
	}
	next, err = validateStartup(next)
	if err != nil {
		return p, err
	}
	var taken bool
	if err := l.db.QueryRow("SELECT EXISTS(SELECT 1 FROM projects WHERE folder = ? AND id <> ?)", next.Folder, id).Scan(&taken); err != nil {
		return p, err
	}
	if taken {
		return p, errors.New("This folder belongs to another project")
	}
	_, err = l.db.Exec("UPDATE projects SET folder = ?, command = ?, url = ? WHERE id = ?", next.Folder, next.Command, next.URL, id)
	if err != nil {
		return p, err
	}
	delete(l.runs, id)
	p.Folder, p.Command, p.URL = next.Folder, next.Command, next.URL
	return p, nil
}

// remove forgets a stopped project. Its folder is left alone.
func (l *Launcher) remove(id int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.runs[id]; r != nil && (r.state == "stopping" || r.cmd != nil && processGroupAlive(r.cmd.Process.Pid)) {
		return errors.New("Stop the project before removing it")
	}
	if _, err := l.db.Exec("DELETE FROM projects WHERE id = ?", id); err != nil {
		return err
	}
	delete(l.runs, id)
	delete(l.lastExit, id)
	// SQLite can reuse the id, so a later project must not inherit this log.
	_ = os.Remove(l.logPath(id))
	return nil
}

// restart ends the current run, then starts a new one. Force skips the graceful stop.
func (l *Launcher) restart(ctx context.Context, id int64, force bool) error {
	if err := l.stopRun(ctx, id, force); err != nil {
		return err
	}
	return l.start(id)
}

func (l *Launcher) start(id int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errors.New("Local Sites is closing")
	}
	if r := l.runs[id]; r != nil {
		if r.state == "running" || r.state == "starting" {
			return nil
		}
		if r.state == "stopping" {
			return errors.New("The project is already stopping")
		}
		if r.cmd != nil && processGroupAlive(r.cmd.Process.Pid) {
			return errors.New("The project's previous run is still active")
		}
	}
	p, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", id))
	if err != nil {
		return err
	}
	if info, err := os.Stat(p.Folder); err != nil || !info.IsDir() {
		return l.failedStart(p.ID, "The project folder could not be found.")
	}
	endpoint, err := projectURL(p.URL)
	if err != nil {
		return err
	}
	connection, err := net.DialTimeout("tcp", endpoint.Host, 300*time.Millisecond)
	if err == nil {
		connection.Close()
		_, scanErr := l.discovery.refresh(l.port, true)
		if scanErr == nil && l.discovery.runningServer(p, l.lastExit[p.ID]).URL != "" {
			return nil
		}
		return l.failedStart(p.ID, "Port "+endpoint.Port()+" is already in use.")
	}
	if !portFree(err) {
		return l.failedStart(p.ID, "Local Sites could not check the project's port.")
	}

	log, err := os.OpenFile(l.logPath(p.ID), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return l.failedStart(p.ID, "Local Sites could not open the project log.")
	}
	cmd := projectCommand(p)
	writer := &limitedLog{file: log, remaining: 512 * 1024}
	cmd.Stdout, cmd.Stderr = writer, writer
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		log.Close()
		return l.failedStart(p.ID, "The startup command could not run.")
	}
	if err := adopt(cmd); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		log.Close()
		return l.failedStart(p.ID, "Local Sites could not manage the startup command.")
	}
	began := time.Now()
	r := &run{cmd: cmd, exited: make(chan struct{}), state: "starting", url: p.URL}
	l.runs[p.ID] = r
	go func() {
		_ = cmd.Wait()
		log.Close()
		l.recordExit(p.ID, r)
		close(r.exited)
	}()
	if _, err := l.db.Exec("UPDATE projects SET last_run = ? WHERE id = ?", began.UnixMilli(), p.ID); err != nil {
		_ = signalGroup(cmd.Process.Pid, true)
		r.state, r.message = "failed", "Local Sites could not save the run."
		return errors.New(r.message)
	}
	go l.observe(p, r, began)
	return nil
}

func (l *Launcher) devServers(refresh bool) ([]DevServer, error) {
	servers, err := l.discovery.refresh(l.port, refresh)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	external := make([]DevServer, 0, len(servers))
	for _, server := range servers {
		if !l.managesDevProcess(server.pid) {
			external = append(external, server)
		}
	}
	return external, nil
}

// The caller holds l.mu so a managed run cannot change during the check.
func (l *Launcher) managesDevProcess(pid int) bool {
	for _, r := range l.runs {
		if r.cmd != nil && managedDevProcess(pid, r.cmd.Process.Pid) {
			return true
		}
	}
	return false
}

func (l *Launcher) stopExternalServer(id string) error {
	if id == "" {
		return errors.New("Choose a running dev server")
	}
	servers, err := l.discovery.refresh(l.port, true)
	if err != nil {
		return errors.New("Couldn’t verify that the dev server is still running")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, server := range servers {
		if server.ID == id && !l.managesDevProcess(server.pid) {
			return stopDevProcess(server.pid, server.started)
		}
	}
	return errors.New("This external dev server has already stopped or restarted")
}

func (l *Launcher) failedStart(id int64, message string) error {
	l.runs[id] = &run{state: "failed", message: message}
	return errors.New(message)
}

func (l *Launcher) observe(p Project, r *run, began time.Time) {
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Timeout:       500 * time.Millisecond,
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-r.exited:
			return
		case <-deadline.C:
			l.mu.Lock()
			if l.runs[p.ID] == r && r.state == "starting" {
				_ = signalGroup(r.cmd.Process.Pid, false)
				r.state, r.message = "failed", "The site didn't respond in time. Check the logs."
			}
			l.mu.Unlock()
			return
		case <-tick.C:
			l.mu.Lock()
			active := l.runs[p.ID] == r && r.state == "starting"
			l.mu.Unlock()
			if !active {
				return
			}
			response, err := client.Get(p.URL)
			if err != nil {
				continue
			}
			response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 400 {
				l.mu.Lock()
				if l.runs[p.ID] == r && r.state == "starting" {
					r.state = "running"
					// Only paces the next launch animation, so a failed write is harmless.
					_, _ = l.db.Exec("UPDATE projects SET start_ms = ? WHERE id = ?", time.Since(began).Milliseconds(), p.ID)
				}
				l.mu.Unlock()
				return
			}
		}
	}
}

func (l *Launcher) recordExit(id int64, r *run) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.runs[id] != r {
		return
	}
	if !processGroupAlive(r.cmd.Process.Pid) {
		r.cmd = nil
		l.lastExit[id] = time.Now()
	}
	switch r.state {
	case "starting":
		r.state, r.message = "failed", "The startup command exited. Check the logs."
	case "running":
		r.state, r.message = "stopped", ""
	}
}

func (l *Launcher) stop(ctx context.Context, id int64) error {
	return l.stopRun(ctx, id, false)
}

func (l *Launcher) stopRun(ctx context.Context, id int64, force bool) error {
	l.mu.Lock()
	r := l.runs[id]
	if r != nil && r.state == "stopping" {
		l.mu.Unlock()
		return errors.New("The project is already stopping")
	}
	if r == nil || r.cmd == nil || !processGroupAlive(r.cmd.Process.Pid) {
		if r != nil && r.cmd != nil {
			l.lastExit[id] = time.Now()
		}
		delete(l.runs, id)
		l.mu.Unlock()
		return nil
	}
	r.state, r.message = "stopping", ""
	pid := r.cmd.Process.Pid
	err := signalGroup(pid, force)
	l.mu.Unlock()
	if err == nil {
		err = waitForGroup(ctx, pid)
	}
	if err == nil && runtime.GOOS == "windows" {
		waitForPortRelease(ctx, r.url)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		r.state, r.message = "failed", "Some project processes didn't stop."
		return errors.New(r.message)
	}
	l.lastExit[id] = time.Now()
	delete(l.runs, id)
	return nil
}

// Windows can report an empty process job before its listening socket closes.
func waitForPortRelease(ctx context.Context, address string) {
	endpoint, err := projectURL(address)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	dialer := net.Dialer{Timeout: 100 * time.Millisecond}
	for {
		connection, err := dialer.DialContext(ctx, "tcp", endpoint.Host)
		if err != nil {
			return
		}
		connection.Close()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func waitForGroup(ctx context.Context, pid int) error {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for processGroupAlive(pid) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return nil
}

func (l *Launcher) close() {
	l.mu.Lock()
	l.closed = true
	var groups []int
	for _, r := range l.runs {
		if r.cmd != nil && processGroupAlive(r.cmd.Process.Pid) {
			pid := r.cmd.Process.Pid
			_ = signalGroup(pid, false)
			groups = append(groups, pid)
		}
	}
	l.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, pid := range groups {
		if waitForGroup(ctx, pid) != nil {
			_ = signalGroup(pid, true)
		}
	}
	l.db.Close()
}

func (l *Launcher) logPath(id int64) string {
	return filepath.Join(l.dir, "project-"+strconv.FormatInt(id, 10)+".log")
}

func (l *Launcher) log(id int64) (string, error) {
	file, err := os.Open(l.logPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > 64*1024 {
		_, _ = file.Seek(-64*1024, io.SeekEnd)
	}
	content, err := io.ReadAll(io.LimitReader(file, 64*1024))
	return string(content), err
}

type limitedLog struct {
	file      *os.File
	remaining int
}

func (l *limitedLog) Write(data []byte) (int, error) {
	size := min(len(data), l.remaining)
	if size != 0 {
		written, err := l.file.Write(data[:size])
		l.remaining -= written
		if err != nil {
			return written, err
		}
	}
	return len(data), nil
}
