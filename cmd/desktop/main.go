package main

import (
	"context"
	"embed"
	"errors"
	"log"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"localsites/internal/localsites"
	"localsites/internal/routing"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	ctx    context.Context
	client *localsites.Client
	start  sync.Mutex
}

func (a *App) Projects() ([]localsites.Site, error) { return a.client.List() }
func (a *App) DevServers(refresh bool) ([]localsites.DevServer, error) {
	return a.client.DevServers(refresh)
}
func (a *App) ExcludedPorts() ([]int, error) { return a.client.ExcludedPorts() }
func (a *App) SetExcludedPorts(ports []int) ([]int, error) {
	return a.client.SetExcludedPorts(ports)
}
func (a *App) ImportProject(project localsites.Project) (localsites.Site, error) {
	return a.client.Import(project)
}
func (a *App) AddressPattern() (string, error) { return a.client.AddressPattern() }

// TurnOnAddresses sets up .start names and proves they open before it returns.
func (a *App) TurnOnAddresses() error {
	binary, err := launcherPath()
	if err != nil {
		return err
	}
	return localsites.SetUp(a.client, binary, func() error { return askPermission("enable") }, func(done string) {
		runtime.EventsEmit(a.ctx, "setup:completed", done)
	})
}

// Mac reports whether this is the Mac app rather than the Windows one.
func (a *App) Mac() bool               { return goruntime.GOOS == "darwin" }
func (a *App) TurnOffAddresses() error { return askPermission("disable") }
func (a *App) StartsAtLogin() bool     { return localsites.StartsAtLogin() }
func (a *App) SetStartsAtLogin(enabled bool) error {
	binary, err := launcherPath()
	if err != nil {
		return err
	}
	return localsites.SetStartAtLogin(binary, enabled)
}
func (a *App) OpenWelcome() {
	runtime.BrowserOpenURL(a.ctx, "http://"+localsites.WelcomeName+"."+routing.Domain)
}

// NeedsMove reports whether the app runs from somewhere that won't last, such as its disk image.
func (a *App) NeedsMove() bool {
	binary, err := os.Executable()
	return err == nil && localsites.Borrowed(localsites.Bundle(binary))
}

func (a *App) MoveToApplications() error {
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	target, err := localsites.MoveToApplications(localsites.Bundle(binary))
	if err != nil {
		return err
	}
	if err := localsites.Detached("/usr/bin/open", "-n", target).Run(); err != nil {
		return errors.New("Local Sites is in Applications now. Open it from there.")
	}
	runtime.Quit(a.ctx)
	return nil
}

// Uninstall removes everything and quits. A development build outside
// Applications is left where it is.
func (a *App) Uninstall() error {
	if err := localsites.Uninstall(a.client, func() error { return askPermission("disable") }); err != nil {
		return err
	}
	binary, err := os.Executable()
	if bundle := localsites.Bundle(binary); err == nil && localsites.InApplications(bundle) {
		if err := localsites.Bin(bundle); err != nil {
			return errors.New("Everything else is gone, but the app couldn't move itself. Drag Local Sites from Applications to the Bin.")
		}
	}
	runtime.Quit(a.ctx)
	return nil
}

func (a *App) UpdateStartup(id int64, settings localsites.StartupSettings) (localsites.Site, error) {
	return a.client.UpdateStartup(id, settings)
}
func (a *App) Start(id int64) (localsites.Site, error) { return a.client.Start(id) }
func (a *App) Stop(id int64) (localsites.Site, error)  { return a.client.Stop(id) }
func (a *App) Restart(id int64, force bool) (localsites.Site, error) {
	return a.client.Restart(id, force)
}
func (a *App) Remove(id int64) error                      { return a.client.Remove(id) }
func (a *App) Detect(folder string) localsites.Suggestion { return localsites.Detect(folder) }

// LauncherCurrent reports whether the running launcher supports everything this app does.
func (a *App) LauncherCurrent() bool {
	version, err := a.client.Version()
	return err == nil && version >= localsites.APIVersion
}

// RestartLauncher replaces the running launcher with the bundled one. Running projects stop.
func (a *App) RestartLauncher() ([]localsites.Site, error) {
	a.start.Lock()
	defer a.start.Unlock()
	binary, err := launcherPath()
	if err != nil {
		return nil, err
	}
	return localsites.Restart(a.client, binary)
}
func (a *App) Logs(id int64) (string, error) { return a.client.Logs(id) }

func (a *App) Connect() ([]localsites.Site, error) {
	a.start.Lock()
	defer a.start.Unlock()
	binary, err := launcherPath()
	if err != nil {
		return nil, err
	}
	return localsites.Connect(a.client, binary)
}

// bundled returns a program shipped inside the app.
func bundled(name string) (string, error) {
	executable, err := os.Executable()
	return filepath.Join(filepath.Dir(executable), "..", "Resources", name), err
}

func launcherPath() (string, error) {
	if goruntime.GOOS == "windows" {
		executable, err := os.Executable()
		return filepath.Join(filepath.Dir(executable), "localsites.exe"), err
	}
	return bundled("localsites")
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

func (a *App) OpenDevServer(address string) error {
	servers, err := a.client.DevServers(false)
	if err != nil {
		return err
	}
	for _, server := range servers {
		if server.URL == address {
			runtime.BrowserOpenURL(a.ctx, address)
			return nil
		}
	}
	return errors.New("This dev server is no longer running")
}

func (a *App) StopDevServer(id string) (bool, error) {
	servers, err := a.client.DevServers(false)
	if err != nil {
		return false, err
	}
	for _, server := range servers {
		if id == "" || server.ID != id {
			continue
		}
		answer, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type: runtime.QuestionDialog, Title: "Stop external dev server?",
			Message: "Stop " + server.URL + "? This also stops any other sites served by the same process.",
			Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No",
		})
		if err != nil || answer != "Yes" {
			return false, err
		}
		err = a.client.StopDevServer(id)
		return err == nil, err
	}
	return false, errors.New("This dev server is no longer running")
}

// Appearance is system, light or dark.
func (a *App) Appearance() string { return localsites.Appearance() }

// SetAppearance saves the look and applies it to the parts of the window the
// page can't reach. That's the title bar on Windows, and nothing on a Mac.
func (a *App) SetAppearance(look string) error {
	if err := localsites.SetAppearance(look); err != nil {
		return err
	}
	switch look {
	case "light":
		runtime.WindowSetLightTheme(a.ctx)
	case "dark":
		runtime.WindowSetDarkTheme(a.ctx)
	default:
		runtime.WindowSetSystemDefaultTheme(a.ctx)
	}
	return nil
}

// windowsLook matches the title bar to the app's own colours. Windows 10 only
// supports plain light and dark ones.
func windowsLook(look string) *windows.Options {
	theme := map[string]windows.Theme{"light": windows.Light, "dark": windows.Dark}[look] // system when absent
	light, dark := windows.RGB(234, 238, 235), windows.RGB(45, 49, 48)
	return &windows.Options{
		WebviewUserDataPath: webviewData(),
		Theme:               theme,
		CustomTheme: &windows.ThemeSettings{
			LightModeTitleBar: light, LightModeTitleBarInactive: light, LightModeBorder: windows.RGB(200, 207, 203), LightModeBorderInactive: windows.RGB(213, 219, 215),
			LightModeTitleText: windows.RGB(26, 33, 29), LightModeTitleTextInactive: windows.RGB(88, 99, 93),
			DarkModeTitleBar: dark, DarkModeTitleBarInactive: dark, DarkModeBorder: windows.RGB(70, 76, 74), DarkModeBorderInactive: windows.RGB(58, 63, 61),
			DarkModeTitleText: windows.RGB(236, 239, 237), DarkModeTitleTextInactive: windows.RGB(167, 177, 172),
		},
	}
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == permissionFlag {
		os.Exit(requestPermission(os.Args[2]))
	}
	client, err := localsites.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == localsites.StartLauncherFlag {
		binary, err := launcherPath()
		if err == nil {
			_, err = localsites.Connect(client, binary)
		}
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == localsites.RemoveAddressesFlag {
		if routing.Installed() && askPermission("disable") != nil {
			os.Exit(1)
		}
		return
	}
	app := &App{client: client}
	// Matches the page behind the first frame.
	background := options.NewRGB(234, 238, 235)
	look := localsites.Appearance()
	if look == "dark" || look == "system" && darkMode() {
		background = options.NewRGB(45, 49, 48)
	}
	err = wails.Run(&options.App{
		Title:            "Local Sites",
		Width:            840,
		Height:           610,
		MinWidth:         530,
		MinHeight:        440,
		BackgroundColour: background,
		Mac:              &mac.Options{TitleBar: mac.TitleBarHiddenInset()},
		Windows:          windowsLook(look),
		OnStartup:        func(ctx context.Context) { app.ctx = ctx },
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
