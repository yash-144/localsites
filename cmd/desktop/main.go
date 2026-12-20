package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"localsites/internal/localsites"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	ctx    context.Context
	client *localsites.Client
	start  sync.Mutex
}

func (a *App) Projects() ([]localsites.Site, error) { return a.client.List() }
func (a *App) ImportProject(project localsites.Project) (localsites.Site, error) {
	return a.client.Import(project)
}
func (a *App) AddressPattern() (string, error) { return a.client.AddressPattern() }
func (a *App) UpdateStartup(id int64, settings localsites.StartupSettings) (localsites.Site, error) {
	return a.client.UpdateStartup(id, settings)
}
func (a *App) Start(id int64) (localsites.Site, error) { return a.client.Start(id) }
func (a *App) Stop(id int64) (localsites.Site, error)  { return a.client.Stop(id) }
func (a *App) Logs(id int64) (string, error)           { return a.client.Logs(id) }

func (a *App) Connect() ([]localsites.Site, error) {
	a.start.Lock()
	defer a.start.Unlock()

	if sites, err := a.client.List(); err == nil {
		return sites, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	helper := filepath.Join(filepath.Dir(executable), "..", "Resources", "localsites")
	cmd := exec.Command(helper, "serve")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var output bytes.Buffer
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		return nil, errors.New("Local Sites couldn't start. Rebuild the app or start the launcher from the CLI.")
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(4 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ticker.C:
			if sites, err := a.client.List(); err == nil {
				return sites, nil
			}
		case <-done:
			if sites, err := a.client.List(); err == nil {
				return sites, nil
			}
			if message := strings.TrimSpace(output.String()); message != "" {
				if message == "Local Sites is already running" {
					done = nil
					continue
				}
				return nil, errors.New(message)
			}
			return nil, errors.New("Local Sites couldn't start. Try opening it again.")
		case <-deadline.C:
			return nil, errors.New("Local Sites took too long to start. Try again.")
		}
	}
}

func (a *App) CopyAddress(address string) error {
	return runtime.ClipboardSetText(a.ctx, address)
}

func (a *App) ChooseFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a project folder"})
}

func (a *App) OpenSite(id int64) error {
	sites, err := a.client.List()
	if err != nil {
		return err
	}
	for _, site := range sites {
		if site.ID == id {
			runtime.BrowserOpenURL(a.ctx, site.Address)
			break
		}
	}
	return nil
}

func main() {
	client, err := localsites.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	app := &App{client: client}
	err = wails.Run(&options.App{
		Title:            "Local Sites",
		Width:            840,
		Height:           610,
		MinWidth:         530,
		MinHeight:        440,
		BackgroundColour: options.NewRGB(20, 25, 35),
		Mac:              &mac.Options{TitleBar: mac.TitleBarHidden(), Appearance: mac.NSAppearanceNameDarkAqua},
		OnStartup:        func(ctx context.Context) { app.ctx = ctx },
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
