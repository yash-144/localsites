package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"

	"localsites/internal/localsites"
)

const permissionFlag = localsites.PermissionFlag

// askPermission shows Windows' permission prompt for this app, then changes the rule.
func askPermission(mode string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return localsites.AskPermission(executable, mode)
}

// requestPermission runs in the copy that has permission.
func requestPermission(mode string) int { return localsites.ChangeAddresses(mode) }

// darkMode reports whether Windows is set to show apps in dark mode.
func darkMode() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	light, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err == nil && light == 0
}

// webviewData keeps the window's browser files in one place the uninstaller can remove.
func webviewData() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Local Sites", "WebView")
}
