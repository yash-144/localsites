package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"localsites/internal/localsites"
	"localsites/internal/routing"
)

const usage = `Usage: localsites COMMAND

  setup              Open projects at names like shop.start
  domains disable    Turn .start addresses off
  status             Show what's working
  import             Add the project in this folder
  list               List projects as JSON
  start NAME         Start a project
  stop NAME          Stop a project
  restart NAME       Restart a project
  logs NAME          Print a project's log
  quit               Stop the launcher and running projects
  serve              Run the launcher here
  uninstall          Remove Local Sites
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
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	if args[0] == "serve" {
		flags := flag.NewFlagSet("serve", flag.ContinueOnError)
		port := flags.Int("port", 0, "browser listener port (default 17380)")
		suffix := flags.String("suffix", "localhost", "browser domain suffix")
		login := flags.Bool("login", false, "exit quietly if a launcher is already running")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *port == 0 {
			*port = routing.ProjectPort
			if value := os.Getenv("LOCAL_SITES_PORT"); value != "" {
				var err error
				*port, err = strconv.Atoi(value)
				if err != nil || *port < 1 || *port > 65535 {
					return errors.New("LOCAL_SITES_PORT must be a port between 1 and 65535")
				}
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
	client, err := localsites.NewClient()
	if err != nil {
		return err
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	if binary, err = filepath.EvalSymlinks(binary); err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	switch args[0] {
	case "setup":
		return setup(client, binary)
	case "status":
		return status(client)
	case "uninstall":
		return uninstall(client, binary)
	case "domains":
		if len(args) == 2 {
			switch args[1] {
			case "status":
				return status(client)
			case "enable":
				return setup(client, binary)
			case "disable":
				return elevated(binary, "disable")()
			}
		}
		return errors.New("Usage: localsites domains status | enable | disable")
	case "quit":
		return client.Shutdown()
	case "list":
		sites, err := client.List()
		if err != nil {
			return err
		}
		return encoder.Encode(sites)
	case "import":
		flags := flag.NewFlagSet("import", flag.ContinueOnError)
		var project localsites.Project
		flags.StringVar(&project.Name, "name", "", "project name")
		flags.StringVar(&project.Folder, "folder", "", "project folder")
		flags.StringVar(&project.Command, "command", "", "startup command")
		flags.StringVar(&project.URL, "url", "", "local HTTP address")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if project.Folder == "" {
			if project.Folder, err = os.Getwd(); err != nil {
				return err
			}
		}
		if project.Folder, err = filepath.Abs(project.Folder); err != nil {
			return err
		}
		found := localsites.Detect(project.Folder)
		if project.Command == "" {
			project.Command = found.Command
		}
		if project.URL == "" {
			project.URL = found.URL
		}
		if project.Command == "" || project.URL == "" {
			return errors.New("Couldn't tell how this project starts. Add -command and -url, for example:\n  localsites import -command \"npm run dev\" -url http://localhost:3000")
		}
		if _, err := localsites.Connect(client, binary); err != nil {
			return err
		}
		site, err := client.Import(project)
		if err != nil {
			return err
		}
		fmt.Printf("%s  %s\n", strings.TrimPrefix(site.Address, "http://"), site.Command)
		return nil
	case "start", "stop", "restart", "logs":
		if len(args) != 2 {
			return fmt.Errorf("Usage: localsites %s NAME", args[0])
		}
		id, err := projectID(client, args[1])
		if err != nil {
			return err
		}
		if args[0] == "logs" {
			logs, err := client.Logs(id)
			if err != nil {
				return err
			}
			fmt.Print(logs)
			return nil
		}
		action := client.Start
		switch args[0] {
		case "stop":
			action = client.Stop
		case "restart":
			action = func(id int64) (localsites.Site, error) { return client.Restart(id, false) }
		}
		site, err := action(id)
		if err != nil {
			return err
		}
		return encoder.Encode(site)
	default:
		return fmt.Errorf("Unknown command %q. Run localsites help to see them all.", args[0])
	}
}

// projectID accepts a name such as shop or shop.start, or the number from list.
func projectID(client *localsites.Client, value string) (int64, error) {
	sites, err := client.List()
	if err != nil {
		return 0, err
	}
	name, _, _ := strings.Cut(strings.ToLower(value), ".")
	for _, site := range sites {
		if site.Slug == name || strconv.FormatInt(site.ID, 10) == value {
			return site.ID, nil
		}
	}
	return 0, fmt.Errorf("No project is called %s", value)
}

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

func setup(client *localsites.Client, binary string) error {
	if !routing.Supported {
		return errors.New(".start addresses aren't available on Windows yet")
	}
	fmt.Println("This adds a rule for .start names, a service on port 80, a login item and the localsites command.")
	if _, err := localsites.Connect(client, binary); err != nil {
		return err
	}
	err := localsites.SetUp(client, binary, elevated(binary, "enable"), func(done string) { fmt.Println("Done  " + done) })
	if err != nil {
		return err
	}
	fmt.Println("\nOpen a project's folder and run: localsites import")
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
	show(err == nil, fmt.Sprintf("Launcher, with %d projects", len(sites)), "Launcher. Open Local Sites to start it.")
	show(routing.Enabled(), ".start addresses", ".start addresses. Run: localsites setup")
	show(localsites.StartsAtLogin(), "Starts when you log in", "Doesn't start when you log in. Run: localsites setup")
	return nil
}

func uninstall(client *localsites.Client, binary string) error {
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
