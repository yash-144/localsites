package localsites

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Suggestion is a best guess at how a folder starts. Empty fields are unknown.
type Suggestion struct {
	Command string `json:"command"`
	URL     string `json:"url"`
}

var scriptPort = regexp.MustCompile(`(?:--port[= ]|-p[= ]?|\bPORT=)(\d{2,5})\b`)

// Checked in order, so frameworks come before the bundlers they're built on.
var defaultPorts = []struct{ dependency, port string }{
	{"next", "3000"}, {"nuxt", "3000"}, {"astro", "4321"}, {"gatsby", "8000"},
	{"@angular/core", "4200"}, {"@remix-run/dev", "5173"}, {"@sveltejs/kit", "5173"},
	{"react-scripts", "3000"}, {"vite", "5173"},
}

// Detect reads a folder's package.json. It never runs anything.
func Detect(folder string) Suggestion {
	var manifest struct {
		Scripts         map[string]string `json:"scripts"`
		Dependencies    map[string]any    `json:"dependencies"`
		DevDependencies map[string]any    `json:"devDependencies"`
	}
	content, err := os.ReadFile(filepath.Join(folder, "package.json"))
	if err != nil || json.Unmarshal(content, &manifest) != nil {
		return Suggestion{}
	}
	var found Suggestion
	var script string
	for _, name := range []string{"dev", "start", "serve"} {
		if script = strings.TrimSpace(manifest.Scripts[name]); script != "" {
			found.Command = packageManager(folder) + " run " + name
			break
		}
	}
	if match := scriptPort.FindStringSubmatch(script); match != nil {
		found.URL = "http://localhost:" + match[1]
		return found
	}
	for _, framework := range defaultPorts {
		if manifest.Dependencies[framework.dependency] != nil || manifest.DevDependencies[framework.dependency] != nil {
			found.URL = "http://localhost:" + framework.port
			break
		}
	}
	return found
}

func packageManager(folder string) string {
	for _, lock := range []struct{ file, manager string }{
		{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
	} {
		if _, err := os.Stat(filepath.Join(folder, lock.file)); err == nil {
			return lock.manager
		}
	}
	return "npm"
}
