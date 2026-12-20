package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#import <Cocoa/Cocoa.h>

// Returns 0 when the command ran, 3 when the person declined, 1 for anything else.
static int runWithPermission(const char *source, char **message) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		NSDictionary *failure = nil;
		NSAppleScript *script = [[NSAppleScript alloc] initWithSource:[NSString stringWithUTF8String:source]];
		if ([script executeAndReturnError:&failure] != nil) return 0;
		if ([failure[NSAppleScriptErrorNumber] intValue] == -128) return 3;
		NSString *text = failure[NSAppleScriptErrorMessage] ?: @"Your Mac couldn't make the change";
		*message = strdup([text UTF8String]);
		return 1;
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unsafe"
)

const permissionFlag = "--ask-permission"

// AppleScript only runs on the main thread.
func init() { runtime.LockOSThread() }

// askPermission shows the Mac's password prompt and runs the address helper.
// It does so from a second copy of this app, so the prompt carries the app's
// name and the window keeps responding behind it.
func askPermission(mode string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	output, err := exec.Command(executable, permissionFlag, mode).CombinedOutput()
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 {
		return errors.New("declined")
	}
	if message := strings.TrimSpace(string(output)); message != "" {
		return errors.New(message)
	}
	return errors.New("Your Mac couldn't make the change. Try again.")
}

// darkMode reads a setting that only exists while dark mode is on.
func darkMode() bool {
	return exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Run() == nil
}

// webviewData only matters on Windows.
func webviewData() string { return "" }

func permissionScript(helper, mode string) string {
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace
	prompt := "Local Sites wants to set up .start addresses."
	if mode == "disable" {
		prompt = "Local Sites wants to remove .start addresses."
	}
	return fmt.Sprintf(`do shell script (quoted form of "%s") & " %s" with prompt "%s" with administrator privileges`, quote(helper), mode, prompt)
}

func requestPermission(mode string) int {
	if mode != "enable" && mode != "disable" {
		return 1
	}
	helper, err := bundled("localsites-router")
	if err != nil {
		return 1
	}
	source := C.CString(permissionScript(helper, mode))
	defer C.free(unsafe.Pointer(source))
	var message *C.char
	code := int(C.runWithPermission(source, &message))
	if message != nil {
		fmt.Fprintln(os.Stderr, C.GoString(message))
		C.free(unsafe.Pointer(message))
	}
	return code
}
