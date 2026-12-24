package localsites

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"localsites/internal/routing"
)

// APIVersion changes when the desktop app needs a newer launcher.
const APIVersion = 7

func Serve(ctx context.Context, port int, suffix string) error {
	ctx, shutdownLauncher := context.WithCancel(ctx)
	defer shutdownLauncher()
	if port < 1 || port > 65535 || suffix == "" || domainCharacters.MatchString(suffix) {
		return errors.New("Enter a valid listener port and domain suffix")
	}
	dir, err := DataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := lockInstance(filepath.Join(dir, "launcher.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if suffix == "localhost" && port == routing.ProjectPort {
		go routing.Answer(ctx)
	}
	go searchPath() // ready before the first project needs it

	launcher, err := newLauncher(dir, suffix, strconv.Itoa(port))
	if err != nil {
		return err
	}
	defer launcher.close()
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	browser, err := net.Listen("tcp", address)
	if err != nil {
		if portTaken(err) {
			return fmt.Errorf("Port %d is already in use. Close the app using it, then try again.", port)
		}
		return fmt.Errorf("could not listen on %s: %w", address, err)
	}
	defer browser.Close()
	ipv6, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(port)))
	if err == nil {
		defer ipv6.Close()
	} else if !noIPv6(err) {
		if portTaken(err) {
			return fmt.Errorf("Port %d is already in use. Close the app using it, then try again.", port)
		}
		return fmt.Errorf("could not listen on IPv6 loopback: %w", err)
	}
	socket := filepath.Join(dir, "launcher.sock")
	if info, err := os.Lstat(socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("The Local Sites socket path is occupied")
		}
		if err := os.Remove(socket); err != nil {
			return err
		}
	}
	control, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer control.Close()

	controlServer := &http.Server{Handler: launcher.control(shutdownLauncher), ReadHeaderTimeout: 3 * time.Second}
	browserServer := &http.Server{Handler: http.HandlerFunc(launcher.browser), ReadHeaderTimeout: 3 * time.Second}
	errs := make(chan error, 3)
	go func() { errs <- controlServer.Serve(control) }()
	go func() { errs <- browserServer.Serve(browser) }()
	if ipv6 != nil {
		go func() { errs <- browserServer.Serve(ipv6) }()
	}
	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	_ = browserServer.Close()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if shutdownErr := controlServer.Shutdown(shutdown); shutdownErr != nil {
		_ = controlServer.Close()
	}
	return err
}

func (l *Launcher) control(shutdown func()) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /address-pattern", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, l.address("{project}"))
	})
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, APIVersion)
	})
	mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, true)
		shutdown()
	})
	mux.HandleFunc("GET /projects", func(w http.ResponseWriter, r *http.Request) {
		sites, err := l.list()
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err)
			return
		}
		sendJSON(w, sites)
	})
	mux.HandleFunc("GET /dev-servers", func(w http.ResponseWriter, r *http.Request) {
		servers, err := l.devServers(r.URL.Query().Get("refresh") == "1")
		if err != nil {
			jsonError(w, http.StatusServiceUnavailable, errors.New("Couldn’t discover local dev servers"))
			return
		}
		sendJSON(w, servers)
	})
	mux.HandleFunc("POST /dev-servers/stop", func(w http.ResponseWriter, r *http.Request) {
		var id string
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&id); err != nil {
			jsonError(w, http.StatusBadRequest, errors.New("Invalid dev server"))
			return
		}
		if err := l.stopExternalServer(id); err != nil {
			jsonError(w, http.StatusConflict, err)
			return
		}
		sendJSON(w, true)
	})
	mux.HandleFunc("GET /excluded-ports", func(w http.ResponseWriter, r *http.Request) {
		ports, err := readExcludedPorts(l.db)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err)
			return
		}
		sendJSON(w, ports)
	})
	mux.HandleFunc("PUT /excluded-ports", func(w http.ResponseWriter, r *http.Request) {
		var ports []int
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&ports); err != nil || ports == nil {
			jsonError(w, http.StatusBadRequest, errors.New("Enter a list of port numbers"))
			return
		}
		saved, err := l.setExcludedPorts(ports)
		if err != nil {
			jsonError(w, http.StatusBadRequest, err)
			return
		}
		sendJSON(w, saved)
	})
	mux.HandleFunc("POST /projects", func(w http.ResponseWriter, r *http.Request) {
		var p Project
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&p); err != nil {
			jsonError(w, http.StatusBadRequest, errors.New("Invalid project settings"))
			return
		}
		p, err := addProject(l.db, p)
		if err != nil {
			jsonError(w, http.StatusBadRequest, err)
			return
		}
		sendJSON(w, l.site(p))
	})
	mux.HandleFunc("PUT /projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			jsonError(w, http.StatusNotFound, errors.New("Project not found"))
			return
		}
		var settings StartupSettings
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&settings); err != nil {
			jsonError(w, http.StatusBadRequest, errors.New("Invalid startup settings"))
			return
		}
		project, err := l.updateStartup(id, settings)
		if errors.Is(err, sql.ErrNoRows) {
			jsonError(w, http.StatusNotFound, errors.New("Project not found"))
			return
		}
		if err != nil {
			jsonError(w, http.StatusBadRequest, err)
			return
		}
		sendJSON(w, l.site(project))
	})
	mux.HandleFunc("DELETE /projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			jsonError(w, http.StatusNotFound, errors.New("Project not found"))
			return
		}
		if err := l.remove(id); err != nil {
			jsonError(w, http.StatusConflict, err)
			return
		}
		sendJSON(w, true)
	})
	mux.HandleFunc("/projects/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		p, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", r.PathValue("id")))
		if err != nil {
			jsonError(w, http.StatusNotFound, errors.New("Project not found"))
			return
		}
		switch {
		case r.Method == "GET" && r.PathValue("action") == "logs":
			logs, err := l.log(p.ID)
			if err != nil {
				jsonError(w, http.StatusInternalServerError, err)
				return
			}
			sendJSON(w, logs)
			return
		case r.Method == "POST" && r.PathValue("action") == "start":
			err = l.start(p.ID)
		case r.Method == "POST" && r.PathValue("action") == "stop":
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			defer cancel()
			err = l.stop(ctx, p.ID)
		case r.Method == "POST" && (r.PathValue("action") == "restart" || r.PathValue("action") == "force-restart"):
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			defer cancel()
			err = l.restart(ctx, p.ID, r.PathValue("action") == "force-restart")
		default:
			jsonError(w, http.StatusNotFound, errors.New("Project action not found"))
			return
		}
		if err != nil {
			jsonError(w, http.StatusConflict, err)
			return
		}
		// Starting a project changes its last run, so send the saved version.
		if saved, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", p.ID)); err == nil {
			p = saved
		}
		sendJSON(w, l.site(p))
	})
	return mux
}

func sendJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func jsonError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (l *Launcher) browser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	host := strings.ToLower(r.Host)
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.TrimSuffix(host, ".")
	if host == "local-sites.localhost" && r.URL.Path == routing.LauncherPath {
		_, _ = io.WriteString(w, routing.LauncherMarker)
		return
	}
	if r.URL.Path == fontPath {
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Header().Set("Content-Type", "font/woff2")
		_, _ = w.Write(launchFont)
		return
	}
	slug, ok := strings.CutSuffix(host, "."+l.suffix)
	if !ok || slug == "" || domainCharacters.MatchString(strings.ReplaceAll(slug, "-", "")) {
		showPage(w, http.StatusNotFound, launchPage{Tone: "rest", Name: host, Message: "This isn’t a project address. Open a project from Local Sites."})
		return
	}
	page := l.page(slug)
	p, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE slug = ?", slug))
	if errors.Is(err, sql.ErrNoRows) && slug == WelcomeName {
		w.Header().Set(welcomeHeader, "ready")
		page.Tone, page.Message = "on", "It works. Your projects open just like this."
		showPage(w, http.StatusOK, page)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		page.Tone, page.Message = "rest", "No project uses this address. Check the spelling, or import the project in Local Sites."
		if near := l.nearest(slug); near != "" {
			suggestion := l.page(near)
			page.Suggestion, page.SuggestionURL = suggestion.Name+suggestion.Suffix, l.address(near)
			page.Message = "No project uses this address. Did you mean " + page.Suggestion + "?"
		}
		showPage(w, http.StatusNotFound, page)
		return
	}
	if err != nil {
		page.Tone, page.Message = "trouble", "Local Sites couldn’t read its project list. Open the app to check it."
		showPage(w, http.StatusServiceUnavailable, page)
		return
	}
	site := l.site(p)
	if r.URL.Path == "/.local-sites-status" {
		message := site.Message
		if message != "" {
			message = advice(message)
		}
		sendJSON(w, struct{ State, Message string }{site.State, message})
		return
	}
	if !p.Opened && r.Method == "GET" && strings.HasSuffix(site.Address, "."+routing.Domain) {
		// Only decides whether the app opens it once more, so a failed write is harmless.
		_, _ = l.db.Exec("UPDATE projects SET opened = 1 WHERE id = ?", p.ID)
	}
	if site.External {
		if _, err := l.discovery.refresh(l.port, true); err != nil {
			page.Tone, page.Message, page.Retry = "trouble", "Local Sites couldn’t check the external server. Try again.", true
			showPage(w, http.StatusServiceUnavailable, page)
			return
		}
		site = l.site(p)
	}
	if site.State != "running" {
		if err := l.start(p.ID); err != nil {
			page.Tone, page.Message, page.Retry = "trouble", advice(err.Error()), true
			showPage(w, http.StatusServiceUnavailable, page)
			return
		}
		site = l.site(p)
	}
	target := site.URL
	if site.External {
		l.mu.Lock()
		target = l.discovery.runningServer(p, l.lastExit[p.ID]).URL
		l.mu.Unlock()
		if target == "" {
			page.Tone, page.Message, page.Retry = "rest", "The external server stopped. Try again to start this project.", true
			showPage(w, http.StatusServiceUnavailable, page)
			return
		}
	}
	destination := strings.TrimSuffix(target, "/") + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		destination += "?" + r.URL.RawQuery
	}
	if site.State == "running" {
		http.Redirect(w, r, destination, http.StatusFound)
		return
	}
	if started, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", p.ID)); err == nil {
		page.ElapsedMS = max(0, time.Now().UnixMilli()-started.LastRun)
	}
	page.Tone, page.Message = "on", "Starting. Your site opens here when it’s ready."
	page.Destination, page.ExpectedMS = destination, p.StartMS
	showPage(w, http.StatusOK, page)
}

// launchPage is what the browser shows while a project isn't ready to open.
type launchPage struct {
	Tone                      string // on, rest or trouble
	Name, Suffix              string
	Message                   string
	Destination               string
	Suggestion, SuggestionURL string
	Retry                     bool
	ElapsedMS, ExpectedMS     int64
}

const fontPath = "/.local-sites-font.woff2"

//go:embed launchui/browser.html
var launchHTML string

//go:embed launchui/mona-sans.woff2
var launchFont []byte

var launchTemplate = template.Must(template.New("launch").Parse(launchHTML))

// page names the address without its port, which people never need to read.
func (l *Launcher) page(slug string) launchPage {
	suffix := strings.TrimPrefix(l.address(slug), "http://"+slug)
	return launchPage{Name: slug, Suffix: strings.TrimSuffix(suffix, ":"+l.port)}
}

// advice turns a launcher message into what to do about it from the browser.
func advice(message string) string {
	message = strings.TrimSuffix(message, ".") + "."
	if strings.HasPrefix(message, "Port ") {
		return message + " Quit the app that’s using it, then try again."
	}
	if before, ok := strings.CutSuffix(message, "Check the logs."); ok {
		return before + "Open Local Sites to see the log."
	}
	return message + " Open Local Sites to fix it."
}

// nearest returns the project address a mistyped one most likely meant.
func (l *Launcher) nearest(slug string) string {
	rows, err := l.db.Query("SELECT slug FROM projects ORDER BY slug")
	if err != nil {
		return ""
	}
	defer rows.Close()
	best, limit := "", min(2, len(slug)/2)+1
	for rows.Next() {
		var candidate string
		if rows.Scan(&candidate) == nil {
			if distance := editDistance(slug, candidate); distance < limit {
				best, limit = candidate, distance
			}
		}
	}
	return best
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := diagonal
			if a[i] != b[j] {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+1, diagonal+1)
		}
	}
	return row[len(b)]
}

func showPage(w http.ResponseWriter, status int, page launchPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = launchTemplate.Execute(w, page)
}
