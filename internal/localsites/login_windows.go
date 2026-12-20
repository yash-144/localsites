package localsites

import (
	"errors"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "Local Sites"
)

// StartsAtLogin reports whether the launcher is set to start when you sign in.
func StartsAtLogin() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	_, _, err = key.GetStringValue(runValue)
	return err == nil
}

// SetStartAtLogin changes what happens at the next sign-in.
func SetStartAtLogin(binary string, enabled bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return errors.New("Local Sites couldn't change your startup apps")
	}
	defer key.Close()
	if enabled {
		// The app starts the launcher without a window. Running localsites.exe
		// directly would leave a console open, and closing it stops the launcher.
		app := filepath.Join(filepath.Dir(binary), "Local Sites.exe")
		err = key.SetStringValue(runValue, `"`+app+`" `+StartLauncherFlag)
	} else if err = key.DeleteValue(runValue); errors.Is(err, registry.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return errors.New("Local Sites couldn't change your startup apps")
	}
	return nil
}

// StartFromLogin has nothing to ask: Windows only starts these apps at sign-in.
func StartFromLogin(string) (bool, error) { return false, nil }

func UnloadLogin() {}
