package routing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// On Windows an ordinary program may use ports 53 and 80, so the launcher answers
// .start itself and there's no separate service. Only the DNS rule, which sends
// .start names to lookupHost, needs an administrator.

// Windows DNS rules can't name a port, so lookups arrive on 53. An address of our
// own keeps that apart from DNS tools, which normally use 127.0.0.1.
const lookupHost = "127.83.84.1"

const (
	ruleComment = "Managed by Local Sites"
	rulesKey    = `SYSTEM\CurrentControlSet\Services\Dnscache\Parameters\DnsPolicyConfig`
	companyKey  = `SOFTWARE\Policies\Microsoft\Windows NT\DNSClient\DnsPolicyConfig`
)

// Installed reports whether the .start rule is on this PC.
func Installed() bool {
	rules, err := registry.OpenKey(registry.LOCAL_MACHINE, rulesKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer rules.Close()
	names, _ := rules.ReadSubKeyNames(-1)
	for _, name := range names {
		rule, err := registry.OpenKey(rules, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		server, _, _ := rule.GetStringValue("GenericDNSServers")
		rule.Close()
		if server == lookupHost {
			return true
		}
	}
	return false
}

func Enabled() bool { return Installed() && Healthy() }

var cachedStatus struct {
	sync.Mutex
	checked time.Time
	enabled bool
}

func Available() bool {
	cachedStatus.Lock()
	defer cachedStatus.Unlock()
	if time.Since(cachedStatus.checked) >= time.Second {
		cachedStatus.enabled = Enabled()
		cachedStatus.checked = time.Now()
	}
	return cachedStatus.enabled
}

// Answer serves .start addresses for as long as the rule exists.
func Answer(ctx context.Context) {
	keepAnswering(ctx, time.Second, Installed, func() (io.Closer, error) {
		return answerAddresses(net.JoinHostPort(lookupHost, "53"), []string{"127.0.0.1:80", "[::1]:80"}, Target())
	})
}

// Preflight finds problems worth fixing before anyone is asked for permission.
func Preflight() error {
	if Healthy() {
		return nil
	}
	if companyRules() {
		return ErrCompany
	}
	for _, host := range []string{"127.0.0.1", "::1"} {
		if connection, err := net.DialTimeout("tcp", net.JoinHostPort(host, "80"), 500*time.Millisecond); err == nil {
			connection.Close()
			return portBusy("80")
		}
	}
	web, err := net.Listen("tcp", "127.0.0.1:80")
	if err != nil {
		return portBusy("80")
	}
	web.Close()
	lookups, err := net.ListenPacket("udp", net.JoinHostPort(lookupHost, "53"))
	if err != nil {
		return portBusy("53")
	}
	return lookups.Close()
}

var ErrCompany = errors.New("Your organization manages DNS on this PC, so Windows would ignore the .start rule. Ask your IT team to allow it.")

// companyRules reports rules set by an organization. Windows ignores a PC's own
// rules as soon as there's one of those.
func companyRules() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, companyKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer key.Close()
	names, _ := key.ReadSubKeyNames(-1)
	return len(names) > 0
}

func portBusy(port string) error {
	owner, _ := powershell("$id = @(Get-NetTCPConnection -State Listen -LocalPort " + port + " -ErrorAction SilentlyContinue) + @(Get-NetUDPEndpoint -LocalPort " + port +
		" -ErrorAction SilentlyContinue) | Select-Object -First 1 -ExpandProperty OwningProcess; (Get-Process -Id $id).ProcessName")
	switch {
	case owner == "" || strings.ContainsAny(owner, "\r\n"):
		owner = "Another app"
	case owner == "System":
		owner = "Windows' own web server (IIS)"
	}
	return fmt.Errorf("%s is already using port %s. Stop it, then try again.", owner, port)
}

func powershell(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	output, err := cmd.Output()
	return strings.TrimSpace(string(output)), err
}

const forgetRule = "Get-DnsClientNrptRule | Where-Object { $_.Comment -eq '" + ruleComment + "' } | Remove-DnsClientNrptRule -Force; "

// Install adds the .start rule. It needs an administrator. The launcher notices
// the rule and starts answering, and setup then opens a real address to check.
func Install() error {
	if companyRules() {
		return ErrCompany
	}
	_, err := powershell(forgetRule + "Add-DnsClientNrptRule -Namespace '." + Domain + "' -NameServers '" + lookupHost + "' -Comment '" + ruleComment + "'; Clear-DnsClientCache")
	if err != nil {
		return errors.New("Windows couldn't add the .start rule. Try again.")
	}
	return nil
}

// Remove takes the rule away again. It needs an administrator.
func Remove() error {
	if _, err := powershell(forgetRule + "Clear-DnsClientCache"); err != nil {
		return errors.New("Windows couldn't remove the .start rule. Try again.")
	}
	return nil
}

// ErrDeclined means the person said no to the permission prompt.
var ErrDeclined = errors.New("declined")

// AskAdministrator runs a program with Windows' permission prompt, waits for it,
// and returns its exit code.
func AskAdministrator(program, arguments string) (int, error) {
	// The shell may use COM to show the prompt, and COM belongs to one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return 0, err
	}
	parameters, err := windows.UTF16PtrFromString(arguments)
	if err != nil {
		return 0, err
	}
	// SHELLEXECUTEINFOW
	info := struct {
		size                              uint32
		mask                              uint32
		window                            windows.HWND
		verb, file, parameters, directory *uint16
		show                              int32
		instance                          windows.Handle
		idList                            uintptr
		class                             *uint16
		classKey                          windows.Handle
		hotKey                            uint32
		icon                              windows.Handle
		process                           windows.Handle
	}{mask: 0x40 /* SEE_MASK_NOCLOSEPROCESS */, verb: verb, file: file, parameters: parameters, show: windows.SW_HIDE}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, failure := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if errors.Is(failure, windows.ERROR_CANCELLED) {
			return 0, ErrDeclined
		}
		return 0, fmt.Errorf("Windows couldn't ask for permission: %w", failure)
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	err = windows.GetExitCodeProcess(info.process, &code)
	return int(code), err
}
