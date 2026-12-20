package localsites

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const appearanceFile = "appearance"

// Appearance returns the chosen look: system, light or dark. It's kept in a file
// because the window needs its colours before the page inside it has loaded.
func Appearance() string {
	dir, err := DataDir()
	if err != nil {
		return "system"
	}
	content, _ := os.ReadFile(filepath.Join(dir, appearanceFile))
	if look := strings.TrimSpace(string(content)); look == "light" || look == "dark" {
		return look
	}
	return "system"
}

func SetAppearance(look string) error {
	if look != "system" && look != "light" && look != "dark" {
		return errors.New("Choose system, light or dark")
	}
	dir, err := DataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, appearanceFile), []byte(look), 0600)
}
