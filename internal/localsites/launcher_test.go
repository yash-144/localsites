package localsites

import (
	"context"
	"database/sql"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestProjectLifecycle(t *testing.T) {
	l, err := newLauncher(t.TempDir(), "localhost", "17999")
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(free.Addr().(*net.TCPAddr).Port)
	free.Close()
	python := "exec python3"
	if runtime.GOOS == "windows" {
		python = "python"
	}
	p, err := addProject(l.db, Project{Name: "Shop", Folder: t.TempDir(), Command: python + " -m http.server --bind 127.0.0.1 " + port, URL: "http://127.0.0.1:" + port})
	if err != nil {
		t.Fatal(err)
	}
	running := func() int {
		t.Helper()
		for range 100 {
			if l.site(p).State == "running" {
				l.mu.Lock()
				defer l.mu.Unlock()
				return l.runs[p.ID].cmd.Process.Pid
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("never ran: %+v", l.site(p))
		return 0
	}
	if err := l.start(p.ID); err != nil {
		t.Fatal(err)
	}
	pid := running()
	if err := l.remove(p.ID); err == nil {
		t.Fatal("removed a running project")
	}
	for _, force := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := l.restart(ctx, p.ID, force)
		cancel()
		if err != nil {
			t.Fatalf("restart with force=%t: %v", force, err)
		}
		next := running()
		if next == pid {
			t.Fatal("restart kept the old process")
		}
		pid = next
	}
	saved, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", p.ID))
	if err != nil || saved.StartMS == 0 {
		t.Fatalf("start time wasn't saved: %+v, %v", saved, err)
	}
	if err := l.stop(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	if err := l.remove(p.ID); err != nil {
		t.Fatal(err)
	}
	if sites, err := l.list(); err != nil || len(sites) != 0 {
		t.Fatalf("project is still listed: %v, %v", sites, err)
	}
	if _, err := os.Stat(l.logPath(p.ID)); !os.IsNotExist(err) {
		t.Fatal("log wasn't deleted")
	}
}

func TestOpensOlderRegistry(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "projects.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE projects (id INTEGER PRIMARY KEY, name TEXT, slug TEXT, folder TEXT, command TEXT, url TEXT, last_run INTEGER);
		INSERT INTO projects VALUES (1, 'Shop', 'shop', '/shop', 'dev', 'http://localhost:1', 5)`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err := openRegistry(dir)
		if err != nil {
			t.Fatal(err)
		}
		p, err := readProject(db.QueryRow("SELECT " + projectColumns + " FROM projects"))
		db.Close()
		if err != nil || p.Slug != "shop" || p.LastRun != 5 {
			t.Fatalf("%+v, %v", p, err)
		}
	}
}

func TestRemembersTheFirstVisit(t *testing.T) {
	l, err := newLauncher(t.TempDir(), "start", "80")
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	p, err := addProject(l.db, Project{Name: "my-app", Folder: t.TempDir(), Command: "exit 1", URL: "http://localhost:4398"})
	if err != nil {
		t.Fatal(err)
	}
	opened := func() bool {
		saved, err := readProject(l.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", p.ID))
		if err != nil {
			t.Fatal(err)
		}
		return saved.Opened
	}
	visit := func(method, path string) {
		l.browser(httptest.NewRecorder(), httptest.NewRequest(method, "http://my-app.start"+path, nil))
	}
	visit("GET", "/.local-sites-status") // the launch page checking in, not a visit
	visit("HEAD", "/")
	if opened() {
		t.Fatal("counted something that wasn't a visit")
	}
	visit("GET", "/")
	if !opened() {
		t.Fatal("forgot the visit")
	}
}

func TestNearest(t *testing.T) {
	l, err := newLauncher(t.TempDir(), "localhost", "17999")
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	if _, err := addProject(l.db, Project{Name: "shop", Folder: t.TempDir(), Command: "x", URL: "http://localhost:3000"}); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]string{"shpo": "shop", "shops": "shop", "journal": "", "a": ""} {
		if got := l.nearest(typed); got != want {
			t.Errorf("nearest(%q) = %q, want %q", typed, got, want)
		}
	}
}

func TestDetect(t *testing.T) {
	for name, test := range map[string]struct {
		manifest, lock string
		want           Suggestion
	}{
		"framework default": {`{"scripts":{"dev":"vite"},"devDependencies":{"vite":"6"}}`, "pnpm-lock.yaml", Suggestion{"pnpm run dev", "http://localhost:5173"}},
		"port in script":    {`{"scripts":{"dev":"next dev -p 4100"},"dependencies":{"next":"16"}}`, "", Suggestion{"npm run dev", "http://localhost:4100"}},
		"unknown server":    {`{"scripts":{"start":"node server.js"}}`, "", Suggestion{Command: "npm run start"}},
		"broken file":       {`{`, "", Suggestion{}},
	} {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(test.manifest), 0600)
		if test.lock != "" {
			_ = os.WriteFile(filepath.Join(dir, test.lock), nil, 0600)
		}
		if got := Detect(dir); got != test.want {
			t.Errorf("%s: got %+v, want %+v", name, got, test.want)
		}
	}
}
