package localsites

import (
	"errors"

	"localsites/internal/routing"
)

// PermissionFlag makes the desktop app change the .start rule and exit. Windows
// starts that copy as an administrator after asking.
const PermissionFlag = "--ask-permission"

// Exit codes, because a program started that way can't share its output.
const (
	changed = iota
	notChanged
	blockedByCompany
)

// AskPermission asks for an administrator, then turns addresses on or off.
func AskPermission(app, mode string) error {
	code, err := routing.AskAdministrator(app, PermissionFlag+" "+mode)
	switch {
	case err != nil:
		return err
	case code == changed:
		return nil
	case code == blockedByCompany:
		return routing.ErrCompany
	case mode == "disable":
		return errors.New("Windows couldn't remove the .start rule. Try again.")
	}
	return errors.New("Windows couldn't add the .start rule. Try again.")
}

// ChangeAddresses does the work once permission is given, and returns an exit code.
func ChangeAddresses(mode string) int {
	var err error
	switch mode {
	case "enable":
		err = routing.Install()
	case "disable":
		err = routing.Remove()
	default:
		return notChanged
	}
	if errors.Is(err, routing.ErrCompany) {
		return blockedByCompany
	}
	if err != nil {
		return notChanged
	}
	return changed
}
