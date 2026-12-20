package localsites

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectsGetTheTerminalPath(t *testing.T) {
	home, tools := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("echo welcome\nexport PATH="+tools+":$PATH\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", home)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", "/usr/bin:/bin")
	if path := readShellPath(); !strings.Contains(path, tools) || strings.Contains(path, "welcome") {
		t.Fatalf("got %q", path)
	}
	t.Setenv("SHELL", "/nonexistent")
	if path := readShellPath(); path != "/usr/bin:/bin" {
		t.Fatalf("without a shell, got %q", path)
	}
}

func TestLoginItem(t *testing.T) {
	t.Setenv("LOCAL_SITES_DATA", filepath.Join(t.TempDir(), "a & b"))
	if StartsAtLogin() {
		t.Fatal("on before it was set")
	}
	if err := SetStartAtLogin("/Applications/Local Sites.app/x", true); err != nil || !StartsAtLogin() {
		t.Fatalf("didn't turn on: %v", err)
	}
	item, _ := login()
	if output, err := exec.Command("/usr/bin/plutil", "-lint", item.path()).CombinedOutput(); err != nil {
		t.Fatal(string(output))
	}
	for range 2 { // turning it off twice is fine
		if err := SetStartAtLogin("", false); err != nil || StartsAtLogin() {
			t.Fatalf("didn't turn off: %v", err)
		}
	}
}

func TestMoveReplacesTheOldApp(t *testing.T) {
	home, source := t.TempDir(), filepath.Join(t.TempDir(), appName)
	t.Setenv("HOME", home)
	old := applications
	applications = t.TempDir()
	defer func() { applications = old }()
	for _, dir := range []string{source, filepath.Join(home, ".Trash"), filepath.Join(applications, appName)} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(source, "new"), nil, 0600)
	_ = os.WriteFile(filepath.Join(applications, appName, "old"), nil, 0600)
	target, err := MoveToApplications(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "new")); err != nil {
		t.Fatal("new app isn't there")
	}
	if _, err := os.Stat(filepath.Join(target, "old")); err == nil {
		t.Fatal("old files were mixed into the new app")
	}
	if binned, _ := filepath.Glob(filepath.Join(home, ".Trash", "Local Sites*.app", "old")); len(binned) != 1 {
		t.Fatal("old app isn't in the Bin")
	}
	if !InApplications(target) || InApplications(source) || !Borrowed("/Volumes/Local Sites/"+appName) || Borrowed(target) {
		t.Fatal("misjudged where the app is")
	}
}

func TestForgetOnlyTakesItsOwnFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCAL_SITES_DATA", dir)
	for _, name := range []string{"projects.sqlite", "project-1.log", "keep.txt"} {
		_ = os.WriteFile(filepath.Join(dir, name), nil, 0600)
	}
	if err := Forget(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 || left[0].Name() != "keep.txt" {
		t.Fatalf("left %v", left)
	}
}

func TestWelcomeAddressIsReserved(t *testing.T) {
	l, err := newLauncher(t.TempDir(), "localhost", "17999")
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	p, err := addProject(l.db, Project{Name: "Hello", Folder: t.TempDir(), Command: "x", URL: "http://localhost:3000"})
	if err != nil || p.Slug != "hello-2" {
		t.Fatalf("%+v, %v", p, err)
	}
	request := httptest.NewRequest("GET", "http://hello.localhost/", nil)
	response := httptest.NewRecorder()
	l.browser(response, request)
	if response.Code != http.StatusOK || response.Header().Get(welcomeHeader) == "" {
		t.Fatalf("welcome page: %d", response.Code)
	}
}
