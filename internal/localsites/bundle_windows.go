package localsites

import "errors"

// App bundles are a Mac idea. On Windows the installer places and removes the app.

func Bundle(string) string       { return "" }
func Borrowed(string) bool       { return false }
func InApplications(string) bool { return false }
func Bin(string) error           { return errors.New("Uninstall Local Sites from Windows Settings") }
func MoveToApplications(string) (string, error) {
	return "", errors.New("Not needed on Windows")
}
