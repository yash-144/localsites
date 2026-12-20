package routing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	serviceID    = "dev.localsites.routing"
	serviceDir   = "/Library/Application Support/Local Sites Routing"
	routerPath   = serviceDir + "/localsites-router"
	plistPath    = "/Library/LaunchDaemons/" + serviceID + ".plist"
	resolverPath = "/etc/resolver/" + Domain
)

var resolver = fmt.Sprintf("# Managed by Local Sites\nnameserver 127.0.0.1\nport %d\ntimeout 2\n", DNSPort)

const launchPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>dev.localsites.routing</string>
  <key>ProgramArguments</key><array><string>/Library/Application Support/Local Sites Routing/localsites-router</string><string>serve</string></array>
  <key>UserName</key><string>_www</string>
  <key>KeepAlive</key><true/>
  <key>ThrottleInterval</key><integer>10</integer>
  <key>Sockets</key><dict>
    <key>http</key><array>
      <dict><key>SockNodeName</key><string>127.0.0.1</string><key>SockServiceName</key><string>80</string><key>SockType</key><string>stream</string><key>SockFamily</key><string>IPv4</string></dict>
      <dict><key>SockNodeName</key><string>::1</string><key>SockServiceName</key><string>80</string><key>SockType</key><string>stream</string><key>SockFamily</key><string>IPv6</string></dict>
    </array>
    <key>dns-udp</key><dict><key>SockNodeName</key><string>127.0.0.1</string><key>SockServiceName</key><string>%d</string><key>SockType</key><string>dgram</string><key>SockFamily</key><string>IPv4</string></dict>
    <key>dns-tcp</key><dict><key>SockNodeName</key><string>127.0.0.1</string><key>SockServiceName</key><string>%d</string><key>SockType</key><string>stream</string><key>SockFamily</key><string>IPv4</string></dict>
  </dict>
</dict></plist>
`

// Answer has nothing to do on a Mac, where a system service answers instead.
func Answer(context.Context) {}

// Preflight has nothing to check yet. Setup does, once it has the access it needs.
func Preflight() error { return nil }

func ServicePlist() string { return fmt.Sprintf(launchPlist, DNSPort, DNSPort) }

func Enabled() bool {
	return matches(resolverPath, resolver) && Healthy()
}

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

func Install() (err error) {
	if os.Geteuid() != 0 {
		return errors.New("macOS administrator approval is required")
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	if source, err = filepath.EvalSymlinks(source); err != nil {
		return err
	}
	if Enabled() && sameFile(source, routerPath) {
		linkCommand(source)
		return nil
	}
	// Replace an older service, or clear what an interrupted setup left.
	if Installed() {
		if err := Remove(); err != nil {
			return err
		}
	}
	if err := checkPorts(); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.Mkdir(serviceDir, 0755); err != nil {
		return err
	}
	loaded := false
	var created []string
	defer func() {
		if err == nil {
			return
		}
		if loaded {
			_ = launchctl("bootout", "system/"+serviceID)
		}
		for i := len(created) - 1; i >= 0; i-- {
			_ = os.Remove(created[i])
		}
		_ = os.Remove(serviceDir)
	}()
	write := func(path string, content io.Reader, mode os.FileMode) error {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		created = append(created, path)
		_, err = io.Copy(f, content)
		return errors.Join(err, f.Close())
	}
	if err := write(routerPath, input, 0755); err != nil {
		return err
	}
	if err := write(plistPath, strings.NewReader(ServicePlist()), 0644); err != nil {
		return err
	}
	if err := launchctl("bootstrap", "system", plistPath); err != nil {
		return err
	}
	loaded = true
	if err := os.MkdirAll(filepath.Dir(resolverPath), 0755); err != nil {
		return err
	}
	if err := write(resolverPath, strings.NewReader(resolver), 0644); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		if Healthy() && resolvesLocally(ctx) {
			linkCommand(source)
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("Local Sites could not verify the .start DNS rule and port 80; setup was rolled back")
}

// Remove undoes setup, including one that was interrupted part way.
func Remove() error {
	if os.Geteuid() != 0 {
		return errors.New("macOS administrator approval is required")
	}
	if exists(plistPath) && !ours(plistPath, "<string>"+serviceID+"</string>") {
		return errors.New("Local Sites could not identify its address service")
	}
	if exists(resolverPath) && !ours(resolverPath, "# Managed by Local Sites") {
		return errors.New("The .start rule was changed outside Local Sites, so it was left alone")
	}
	_ = launchctl("bootout", "system/"+serviceID)
	if launchctl("print", "system/"+serviceID) == nil {
		return errors.New("The address service didn't stop. Restart your Mac, then try again.")
	}
	for _, path := range []string{resolverPath, plistPath, routerPath, serviceDir} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	unlinkCommand()
	return nil
}

func ours(path, mark string) bool {
	content, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(content), mark)
}

const commandPath = "/usr/local/bin/localsites"

// linkCommand puts localsites on the PATH. Addresses work without it, so a
// problem here never fails setup, and someone else's file is never replaced.
func linkCommand(router string) {
	target := filepath.Join(filepath.Dir(router), "localsites")
	if _, err := os.Stat(target); err != nil {
		return
	}
	unlinkCommand()
	if os.MkdirAll(filepath.Dir(commandPath), 0755) == nil {
		_ = os.Symlink(target, commandPath)
	}
}

func unlinkCommand() {
	if target, err := os.Readlink(commandPath); err == nil && filepath.Base(target) == "localsites" &&
		(strings.Contains(target, "Local Sites.app/") || !exists(target)) {
		_ = os.Remove(commandPath)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sameFile(a, b string) bool {
	first, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	second, err := os.ReadFile(b)
	return err == nil && bytes.Equal(first, second)
}

// Installed reports whether any part of address setup is on this Mac, working or not.
func Installed() bool { return exists(plistPath) || exists(resolverPath) || exists(serviceDir) }

// portOwner names the program listening on a port. It needs administrator
// access to see other people's programs, which setup has.
func portOwner(port string) string {
	output, _ := exec.Command("/usr/sbin/lsof", "-nP", "-iTCP:"+port, "-sTCP:LISTEN", "-t").Output()
	pid, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	if pid == "" {
		return ""
	}
	path, _ := exec.Command("/bin/ps", "-p", pid, "-o", "comm=").Output()
	return filepath.Base(strings.TrimSpace(string(path)))
}

func portBusy(port string) error {
	owner := portOwner(port)
	if owner == "" || owner == "." {
		owner = "Another app"
	}
	return fmt.Errorf("%s is already using port %s. Quit it, then try again.", owner, port)
}

func checkPorts() error {
	// A server on every address still allows a second one on 127.0.0.1, which
	// would quietly take its local visitors. Ask first.
	for _, host := range []string{"127.0.0.1", "::1"} {
		if connection, err := net.DialTimeout("tcp", net.JoinHostPort(host, "80"), 500*time.Millisecond); err == nil {
			connection.Close()
			return portBusy("80")
		}
	}
	addresses := []struct{ network, address string }{
		{"tcp4", "127.0.0.1:80"}, {"tcp6", "[::1]:80"}, {"tcp4", "127.0.0.1:" + strconv.Itoa(DNSPort)},
	}
	for _, address := range addresses {
		socket, err := net.Listen(address.network, address.address)
		if err != nil {
			if errors.Is(err, syscall.EADDRINUSE) {
				_, port, _ := net.SplitHostPort(address.address)
				return portBusy(port)
			}
			return fmt.Errorf("Local Sites could not claim %s: %w", address.address, err)
		}
		defer socket.Close()
	}
	socket, err := net.ListenPacket("udp4", "127.0.0.1:"+strconv.Itoa(DNSPort))
	if err != nil {
		return fmt.Errorf("Local Sites could not start its DNS listener: %w", err)
	}
	return socket.Close()
}

func resolvesLocally(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()
	name := fmt.Sprintf("local-sites-check-%d.%s", time.Now().UnixNano(), Domain)
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, name)
	if err != nil || len(ips) == 0 {
		return false
	}
	for _, address := range ips {
		if !address.IP.IsLoopback() {
			return false
		}
	}
	return true
}

func matches(path, content string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && bytes.Equal(data, []byte(content))
}

func launchctl(args ...string) error {
	output, err := exec.Command("/bin/launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("could not configure the Local Sites service: %s", strings.TrimSpace(string(output)))
	}
	return nil
}
