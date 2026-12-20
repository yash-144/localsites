package localsites

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The launcher is an ordinary LaunchAgent file. Apple's newer login item API
// expects a signed app, and this one may be unsigned.
type loginItem struct{ label, dir, data string }

func login() (loginItem, error) {
	if os.Getenv("LOCAL_SITES_DATA") != "" {
		// A separate data folder is for development. Keep it out of the real login items.
		data, err := DataDir()
		return loginItem{"dev.localsites.launcher.dev", data, data}, err
	}
	home, err := os.UserHomeDir()
	return loginItem{"dev.localsites.launcher", filepath.Join(home, "Library/LaunchAgents"), ""}, err
}

func (l loginItem) path() string   { return filepath.Join(l.dir, l.label+".plist") }
func (l loginItem) domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

func (l loginItem) plist(binary string) string {
	escape := func(value string) string {
		var out bytes.Buffer
		_ = xml.EscapeText(&out, []byte(value))
		return out.String()
	}
	environment := ""
	if l.data != "" {
		environment = "\n  <key>EnvironmentVariables</key><dict><key>LOCAL_SITES_DATA</key><string>" + escape(l.data) +
			"</string><key>LOCAL_SITES_PORT</key><string>" + escape(os.Getenv("LOCAL_SITES_PORT")) + "</string></dict>"
	}
	// Restart after a crash, but not after someone quits it on purpose.
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>` + l.label + `</string>
  <key>ProgramArguments</key><array><string>` + escape(binary) + `</string><string>serve</string><string>-login</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
  <key>ThrottleInterval</key><integer>10</integer>
  <key>ProcessType</key><string>Interactive</string>` + environment + `
</dict></plist>
`
}

// StartsAtLogin reports whether the launcher is set to start when you log in.
func StartsAtLogin() bool {
	item, err := login()
	if err != nil {
		return false
	}
	_, err = os.Stat(item.path())
	return err == nil
}

// SetStartAtLogin changes what happens at the next login. It leaves a launcher
// that's already running alone, so no projects stop.
func SetStartAtLogin(binary string, enabled bool) error {
	item, err := login()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(item.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New("Local Sites couldn't change your login items")
		}
		return nil
	}
	if err := os.MkdirAll(item.dir, 0755); err != nil {
		return err
	}
	content := []byte(item.plist(binary))
	if current, err := os.ReadFile(item.path()); err == nil && bytes.Equal(current, content) {
		return nil
	}
	if err := os.WriteFile(item.path(), content, 0644); err != nil {
		return errors.New("Local Sites couldn't change your login items")
	}
	return nil
}

// StartFromLogin asks the system to run the launcher now, so it's supervised.
// It reports false when the launcher isn't a login item.
func StartFromLogin(binary string) (bool, error) {
	if !StartsAtLogin() {
		return false, nil
	}
	// The app may have moved or been updated since the last login.
	if err := SetStartAtLogin(binary, true); err != nil {
		return false, err
	}
	item, err := login()
	if err != nil {
		return false, err
	}
	_ = exec.Command("/bin/launchctl", "bootout", item.domain()+"/"+item.label).Run()
	// Unloading finishes a moment after launchctl returns.
	var output []byte
	for range 10 {
		output, err = exec.Command("/bin/launchctl", "bootstrap", item.domain(), item.path()).CombinedOutput()
		if err == nil {
			return true, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false, fmt.Errorf("launchctl: %s", strings.TrimSpace(string(output)))
}

// UnloadLogin stops the system from supervising the launcher until the next login.
func UnloadLogin() {
	if item, err := login(); err == nil {
		_ = exec.Command("/bin/launchctl", "bootout", item.domain()+"/"+item.label).Run()
	}
}
