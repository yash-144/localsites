package main

import (
	"errors"
	"path/filepath"

	"localsites/internal/localsites"
	"localsites/internal/routing"
)

const setupAdds = "This adds a rule for .start names and starts Local Sites when you sign in."

// elevated asks for an administrator through the desktop app, so the prompt shows its name.
func elevated(binary, mode string) func() error {
	return func() error {
		err := localsites.AskPermission(filepath.Join(filepath.Dir(binary), "Local Sites.exe"), mode)
		if errors.Is(err, routing.ErrDeclined) {
			return errors.New("Nothing was changed")
		}
		return err
	}
}
