package localsites

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const appName = "Local Sites.app"

var applications = "/Applications"

// Bundle returns the app that a binary belongs to, or "" outside one.
func Bundle(binary string) string {
	for dir := filepath.Dir(binary); dir != "/" && dir != "."; dir = filepath.Dir(dir) {
		if filepath.Base(dir) == appName {
			return dir
		}
	}
	return ""
}

// Borrowed reports whether an app runs from a place that won't last: a disk
// image, or the temporary copy macOS makes of a freshly downloaded app.
func Borrowed(bundle string) bool {
	return strings.HasPrefix(bundle, "/Volumes/") || strings.Contains(bundle, "/AppTranslocation/")
}

// MoveToApplications copies the app into Applications and returns its new place.
func MoveToApplications(bundle string) (string, error) {
	target := filepath.Join(applications, appName)
	if _, err := os.Stat(target); err == nil {
		if err := Bin(target); err != nil {
			return "", errors.New("Local Sites couldn't replace the copy in Applications. Remove it, then try again.")
		}
	}
	if err := exec.Command("/usr/bin/ditto", bundle, target).Run(); err != nil {
		return "", errors.New("Local Sites couldn't copy itself to Applications. Drag it there instead.")
	}
	return target, nil
}

// InApplications guards against binning a development build.
func InApplications(bundle string) bool {
	home, _ := os.UserHomeDir()
	dir := filepath.Dir(bundle)
	return bundle != "" && (dir == applications || dir == filepath.Join(home, "Applications"))
}

// Bin moves an app to the Bin, where it can still be put back.
func Bin(bundle string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(filepath.Base(bundle), ".app")
	return os.Rename(bundle, filepath.Join(home, ".Trash", fmt.Sprintf("%s %s.app", name, time.Now().Format("2006-01-02 15.04.05"))))
}
