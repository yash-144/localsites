package main

import (
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"localsites/internal/updates"
)

// Set by the platform build scripts from VERSION.
var appVersion string

type BuildInfo struct {
	Version string `json:"version"`
	Arch    string `json:"arch"`
}

func (a *App) BuildInfo() BuildInfo {
	return BuildInfo{Version: appVersion, Arch: goruntime.GOARCH}
}

func (a *App) CheckForUpdate() (string, error) {
	return updates.Check(a.ctx, appVersion, goruntime.GOOS)
}

func (a *App) DownloadUpdate(version string) error {
	url, err := updates.DownloadURL(appVersion, version, goruntime.GOOS)
	if err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, url)
	return nil
}

func (a *App) OpenReleaseNotes(version string) {
	runtime.BrowserOpenURL(a.ctx, updates.ReleaseNotesURL(version))
}

func (a *App) OpenWebsite() {
	runtime.BrowserOpenURL(a.ctx, updates.Website)
}
