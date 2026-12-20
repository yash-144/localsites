package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

const setupAdds = "This adds a rule for .start names, a service on port 80 and a login item."

// elevated runs the address helper as an administrator, asking in this terminal.
func elevated(binary, mode string) func() error {
	return func() error {
		cmd := exec.Command("sudo", filepath.Join(filepath.Dir(binary), "localsites-router"), mode)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if cmd.Run() != nil {
			return errors.New("Nothing was changed")
		}
		return nil
	}
}
