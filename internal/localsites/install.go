package localsites

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"localsites/internal/routing"
)

// StartLauncherFlag makes the desktop app start the launcher and exit without a window.
const StartLauncherFlag = "--start-launcher"

// RemoveAddressesFlag makes the desktop app turn .start addresses off and exit, for the Windows uninstaller.
const RemoveAddressesFlag = "--remove-addresses"

// Connect returns the project list, starting the launcher first if it isn't running.
func Connect(client *Client, binary string) ([]Site, error) {
	if sites, err := client.List(); err == nil {
		return sites, nil
	}
	var output bytes.Buffer
	var done chan error
	if supervised, _ := StartFromLogin(binary); !supervised {
		cmd := Detached(binary, "serve")
		cmd.Stdout, cmd.Stderr = &output, &output
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		done = make(chan error, 1)
		go func() { done <- cmd.Wait() }()
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(6 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ticker.C:
			if sites, err := client.List(); err == nil {
				return sites, nil
			}
		case <-done:
			if sites, err := client.List(); err == nil {
				return sites, nil
			}
			if message := strings.TrimSpace(output.String()); message != "" && message != ErrRunning.Error() {
				return nil, errors.New(message)
			} else if message == "" {
				return nil, errors.New("Local Sites couldn't start. Try opening it again.")
			}
			done = nil // another launcher is on its way up
		case <-deadline.C:
			return nil, errors.New("Local Sites took too long to start. Try again.")
		}
	}
}

// stopLauncher ends the running launcher, if there is one.
func stopLauncher(client *Client) error {
	if client.Shutdown() != nil {
		askToStop() // the first launchers had no shutdown request
	}
	return WaitForExit(6 * time.Second)
}

// Restart replaces the running launcher. Running projects stop.
func Restart(client *Client, binary string) ([]Site, error) {
	if err := stopLauncher(client); err != nil {
		return nil, errors.New("The launcher didn't stop. Restart your computer, then open Local Sites again.")
	}
	return Connect(client, binary)
}

// SetUp turns on .start addresses and proves they work. The permission step comes
// first, so declining it leaves the computer unchanged.
func SetUp(client *Client, binary string, permit func() error, step func(string)) error {
	if version, err := client.Version(); err != nil || version < APIVersion {
		return errors.New("An older launcher is running. Restart it, then set up addresses.")
	}
	if err := routing.Preflight(); err != nil {
		return err
	}
	if err := permit(); err != nil {
		return err
	}
	step(".start addresses")
	if err := SetStartAtLogin(binary, true); err != nil {
		return err
	}
	step("Starts when you log in")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := CheckWelcome(ctx, routing.Domain); err != nil {
		return err
	}
	step("http://" + WelcomeName + "." + routing.Domain + " opened")
	return nil
}

// Uninstall removes everything Local Sites added, except the app itself.
func Uninstall(client *Client, permit func() error) error {
	if routing.Installed() {
		if err := permit(); err != nil {
			return err
		}
	}
	if err := SetStartAtLogin("", false); err != nil {
		return err
	}
	UnloadLogin()
	if err := stopLauncher(client); err != nil {
		return errors.New("A project didn't stop. Stop it, then uninstall again.")
	}
	return Forget()
}
