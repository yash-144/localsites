package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/pkg/browser"

	"localsites/internal/localsites"
	"localsites/internal/routing"
)

var appVersion = "dev"

const usage = `Usage: localsites COMMAND [OPTIONS]

  import [OPTIONS]   Add a project (defaults to the current folder)
  list               List projects and their status as JSON
  open NAME          Open a project's local address in your browser
  start NAME         Start a project
  stop NAME          Stop a project
  restart NAME       Restart a project
  logs NAME          Print a project's log
  edit NAME OPTIONS  Change a stopped project's folder, command, or URL
  remove NAME        Remove a stopped project from Local Sites
  status             Show launcher and address setup status
  setup              Enable .start addresses and start at sign-in
  domains ACTION     Show, enable, or disable .start addresses
  restart-launcher   Restart the launcher and stop running projects
  quit               Stop the launcher and running projects
  serve [OPTIONS]    Run the launcher in the foreground
  uninstall          Remove Local Sites
  version            Show the installed version

NAME can be a project slug, address, or numeric ID from list.
Run localsites import --help or localsites edit --help for options.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	command, options := args[0], args[1:]
	if command == "help" || command == "-h" || command == "--help" {
		fmt.Print(usage)
		return nil
	}
	switch command {
	case "version", "--version":
		if len(options) != 0 {
			return errors.New("Usage: localsites version")
		}
		fmt.Println(appVersion)
		return nil
	case "serve":
		return serve(options)
	case "domains":
		if len(options) != 1 {
			return errors.New("Usage: localsites domains status | enable | disable")
		}
		switch options[0] {
		case "status":
			command = "status"
		case "enable":
			command = "setup"
		case "disable":
			command = "disable-domains"
		default:
			return errors.New("Usage: localsites domains status | enable | disable")
		}
	case "import", "edit":
		return configureProject(command, options)
	case "open", "start", "stop", "restart", "logs", "remove":
		if len(options) != 1 || strings.HasPrefix(options[0], "-") {
			return fmt.Errorf("Usage: localsites %s NAME", command)
		}
		return projectAction(command, options[0])
	case "status", "setup", "uninstall", "quit", "list", "restart-launcher":
		if len(options) != 0 {
			return fmt.Errorf("Usage: localsites %s", command)
		}
	default:
		return fmt.Errorf("Unknown command %q. Run localsites help to see them all.", command)
	}

	client, err := localsites.NewClient()
	if err != nil {
		return err
	}
	switch command {
	case "status":
		return status(client)
	case "quit":
		return client.Shutdown()
	}
	binary, err := executable()
	if err != nil {
		return err
	}
	switch command {
	case "setup":
		return setup(client, binary)
	case "disable-domains":
		return elevated(binary, "disable")()
	case "uninstall":
		return uninstall(client, binary)
	case "restart-launcher":
		_, err := localsites.Restart(client, binary)
		return err
	default: // list
		sites, err := localsites.Connect(client, binary)
		if err != nil {
			return err
		}
		return printJSON(sites)
	}
}

func serve(args []string) error {
	flags := flag.NewFlagSet("localsites serve", flag.ContinueOnError)
	port := flags.Int("port", 0, "browser listener port (defaults to LOCAL_SITES_PORT or 17380)")
	suffix := flags.String("suffix", "localhost", "browser domain suffix")
	login := flags.Bool("login", false, "exit quietly if a launcher is already running")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("Usage: localsites serve [OPTIONS]")
	}
	if *port == 0 {
		*port = routing.ProjectPort
		if value := os.Getenv("LOCAL_SITES_PORT"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 65535 {
				return errors.New("LOCAL_SITES_PORT must be a port between 1 and 65535")
			}
			*port = n
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	err := localsites.Serve(ctx, *port, *suffix)
	if *login && errors.Is(err, localsites.ErrRunning) {
		return nil // a failure would make the system keep retrying
	}
	return err
}

func executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func connect() (*localsites.Client, []localsites.Site, error) {
	client, err := localsites.NewClient()
	if err != nil {
		return nil, nil, err
	}
	binary, err := executable()
	if err != nil {
		return nil, nil, err
	}
	sites, err := localsites.Connect(client, binary)
	return client, sites, err
}

func findProject(sites []localsites.Site, value string) (localsites.Site, error) {
	target := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(value), "http://"), "/")
	for _, site := range sites {
		if strconv.FormatInt(site.ID, 10) == value {
			return site, nil
		}
	}
	for _, site := range sites {
		address := strings.TrimPrefix(site.Address, "http://")
		if site.Slug == target || site.Slug+"."+routing.Domain == target || address == target {
			return site, nil
		}
	}
	return localsites.Site{}, fmt.Errorf("No project matches %q. Run localsites list to see projects.", value)
}

func projectAction(command, name string) error {
	client, sites, err := connect()
	if err != nil {
		return err
	}
	site, err := findProject(sites, name)
	if err != nil {
		return err
	}
	switch command {
	case "open":
		return browser.OpenURL(site.Address)
	case "logs":
		logs, err := client.Logs(site.ID)
		if err != nil {
			return err
		}
		fmt.Print(logs)
		return nil
	case "remove":
		return client.Remove(site.ID)
	case "start":
		site, err = client.Start(site.ID)
	case "stop":
		site, err = client.Stop(site.ID)
	case "restart":
		site, err = client.Restart(site.ID, false)
	}
	if err != nil {
		return err
	}
	return printJSON(site)
}

func printJSON(value any) error {
	return json.NewEncoder(os.Stdout).Encode(value)
}

func setup(client *localsites.Client, binary string) error {
	fmt.Println(setupAdds)
	if _, err := localsites.Connect(client, binary); err != nil {
		return err
	}
	err := localsites.SetUp(client, binary, elevated(binary, "enable"), func(done string) {
		fmt.Println("Done  " + map[string]string{
			"addresses": ".start addresses",
			"login":     "Starts when you log in",
			"verified":  "Checked " + localsites.WelcomeName + "." + routing.Domain,
		}[done])
	})
	if err != nil {
		return err
	}
	fmt.Println("\nRun localsites import in a project folder to add it.")
	return nil
}

func status(client *localsites.Client) error {
	show := func(ok bool, good, bad string) {
		if ok {
			fmt.Println("Working  " + good)
		} else {
			fmt.Println("Off      " + bad)
		}
	}
	sites, err := client.List()
	show(err == nil, fmt.Sprintf("Launcher, with %d projects", len(sites)), "Launcher. Run localsites list to start it.")
	show(routing.Enabled(), ".start addresses", ".start addresses. Run: localsites setup")
	show(localsites.StartsAtLogin(), "Starts when you log in", "Doesn't start when you log in. Run: localsites setup")
	return nil
}

func uninstall(client *localsites.Client, binary string) error {
	if runtime.GOOS == "windows" {
		return errors.New("To uninstall, go to Windows Settings, Apps, Installed apps")
	}
	fmt.Print("This stops running projects and removes the app, .start addresses, your project list and logs.\nYour project folders stay where they are. Continue? [y/N] ")
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
		fmt.Println("Nothing was changed")
		return nil
	}
	if err := localsites.Uninstall(client, elevated(binary, "disable")); err != nil {
		return err
	}
	if bundle := localsites.Bundle(binary); localsites.InApplications(bundle) {
		if err := localsites.Bin(bundle); err != nil {
			return fmt.Errorf("Everything else is gone, but the app couldn't be moved. Delete %s yourself.", bundle)
		}
	}
	fmt.Println("Local Sites is uninstalled")
	return nil
}
