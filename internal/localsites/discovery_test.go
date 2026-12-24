package localsites

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestExternalDevServer(t *testing.T) {
	binary, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is needed for the external server fixture")
	}
	l, err := newLauncher(t.TempDir(), "localhost", "17999")
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()

	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "package.json"), []byte(`{"scripts":{"dev":"some-dev-server"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(folder, "server.js")
	const script = `require('node:http').createServer((_, response) => response.end('ready'))
		.listen(0, '127.0.0.1', function () { console.log(this.address().port) })`
	if err := os.WriteFile(entry, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	process := exec.CommandContext(ctx, binary, entry)
	process.Dir = folder
	process.Stderr = os.Stderr
	output, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	ready := make(chan string, 1)
	done := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(output)
		if scanner.Scan() {
			ready <- scanner.Text()
		}
		_ = process.Wait()
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })
	var port string
	select {
	case port = <-ready:
	case <-done:
		t.Fatal("fixture exited before listening")
	case <-time.After(10 * time.Second):
		t.Fatal("fixture did not report its listening port")
	}

	endpoint := "http://" + net.JoinHostPort("127.0.0.1", port)
	servers, err := l.discovery.refresh(l.port, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(servers, func(server DevServer) bool {
		return server.URL == endpoint && sameProjectFolder(server.Folder, folder) && server.Command == "npm run dev"
	}) {
		t.Fatalf("did not discover the external server at %s", endpoint)
	}
	number, _ := strconv.Atoi(port)
	if _, err := l.setExcludedPorts([]int{number}); err != nil {
		t.Fatal(err)
	}
	servers, err = l.devServers(false)
	if err != nil || slices.ContainsFunc(servers, func(server DevServer) bool { return server.URL == endpoint }) {
		t.Fatalf("excluded port still appears in discovery: %s, %v", endpoint, err)
	}
	if _, err := l.setExcludedPorts(nil); err != nil {
		t.Fatal(err)
	}
	servers, err = l.devServers(false)
	if err != nil || !slices.ContainsFunc(servers, func(server DevServer) bool { return server.URL == endpoint }) {
		t.Fatalf("server did not reappear after removing the exclusion: %s, %v", endpoint, err)
	}
	project, err := addProject(l.db, Project{Name: "External", Folder: folder, Command: "npm run dev", URL: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	if site := l.site(project); site.State != "running" || !site.External {
		t.Fatalf("imported project is not marked as external: %+v", site)
	}
	if wrong := (Project{Folder: t.TempDir(), URL: endpoint}); l.discovery.runningServer(wrong, time.Time{}).URL != "" {
		t.Fatal("matched an unrelated project using the same port")
	}
	response := httptest.NewRecorder()
	l.browser(response, httptest.NewRequest("GET", "http://external.localhost:17999/nested?value=1", nil))
	if response.Code != http.StatusFound || response.Header().Get("Location") != endpoint+"/nested?value=1" {
		t.Fatalf("unexpected response: %d, %q", response.Code, response.Header().Get("Location"))
	}
	if err := l.stop(context.Background(), project.ID); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	l.browser(response, httptest.NewRequest("GET", "http://external.localhost:17999/", nil))
	if response.Code != http.StatusFound {
		t.Fatal("stopping through Local Sites ended the external server")
	}
	if err := l.stopExternalServer(l.site(project).ExternalID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("external server did not stop")
	}
	if _, err := l.discovery.refresh(l.port, true); err != nil {
		t.Fatal(err)
	}
	if site := l.site(project); site.State != "stopped" || site.External {
		t.Fatalf("project did not return to stopped: %+v", site)
	}
}

func TestExcludedPortsPersist(t *testing.T) {
	dir := t.TempDir()
	l, err := newLauncher(dir, "localhost", "17999")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{3000, 5173}
	saved, err := l.setExcludedPorts([]int{5173, 3000, 5173})
	if err != nil || !slices.Equal(saved, want) {
		l.close()
		t.Fatalf("unexpected saved ports: %v, %v", saved, err)
	}
	if _, err := l.setExcludedPorts([]int{65536}); err == nil {
		l.close()
		t.Fatal("accepted an invalid port")
	}
	l.close()
	reopened, err := newLauncher(dir, "localhost", "17999")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.close()
	if !slices.Equal(reopened.discovery.excluded, want) {
		t.Fatalf("unexpected ports after reopening: %v", reopened.discovery.excluded)
	}
}
