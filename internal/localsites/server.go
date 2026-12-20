package localsites

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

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

	launcher, err := newLauncher(dir, suffix, strconv.Itoa(port))
	if err != nil {
		return err
	}
	defer launcher.close()
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	browser, err := net.Listen("tcp", address)
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			return fmt.Errorf("Port %d is already in use. Close the app using it, then try again.", port)
		}
		return fmt.Errorf("could not listen on %s: %w", address, err)
	}
	defer browser.Close()
	ipv6, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(port)))
	if err == nil {
		defer ipv6.Close()
	} else if !errors.Is(err, syscall.EAFNOSUPPORT) && !errors.Is(err, syscall.EADDRNOTAVAIL) {
		if errors.Is(err, syscall.EADDRINUSE) {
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
		default:
			jsonError(w, http.StatusNotFound, errors.New("Project action not found"))
			return
		}
		if err != nil {
			jsonError(w, http.StatusConflict, err)
			return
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
	slug, ok := strings.CutSuffix(host, "."+l.suffix)
	if !ok || slug == "" || domainCharacters.MatchString(strings.ReplaceAll(slug, "-", "")) {
		showPage(w, http.StatusNotFound, launchPage{Title: "Unknown local domain", Message: "Open a project address from Local Sites."})
		return
	}
	p, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE slug = ?", slug))
	if errors.Is(err, sql.ErrNoRows) {
		showPage(w, http.StatusNotFound, launchPage{Title: "Unknown local domain", Message: "Check the address or open a project from Local Sites."})
		return
	}
	if err != nil {
		showPage(w, http.StatusServiceUnavailable, launchPage{Title: "Local Sites is unavailable", Message: "Check the launcher in Local Sites."})
		return
	}
	site := l.site(p)
	if r.URL.Path == "/.local-sites-status" {
		sendJSON(w, struct{ State, Message string }{site.State, site.Message})
		return
	}
	if site.State != "running" {
		if err := l.start(p.ID); err != nil {
			showPage(w, http.StatusServiceUnavailable, launchPage{Title: "Couldn't open " + p.Name, Message: err.Error() + " Open Local Sites for more details."})
			return
		}
		site = l.site(p)
	}
	destination := strings.TrimSuffix(site.URL, "/") + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		destination += "?" + r.URL.RawQuery
	}
	if site.State == "running" {
		http.Redirect(w, r, destination, http.StatusFound)
		return
	}
	showPage(w, http.StatusOK, launchPage{Title: "Starting " + p.Name, Message: "Waiting for the site to open…", Destination: destination})
}

type launchPage struct{ Title, Message, Destination string }

//go:embed launchui/browser.html
var launchHTML string

var launchTemplate = template.Must(template.New("launch").Parse(launchHTML))

func showPage(w http.ResponseWriter, status int, page launchPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = launchTemplate.Execute(w, page)
}
