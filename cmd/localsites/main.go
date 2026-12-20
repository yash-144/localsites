package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"localsites/internal/localsites"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("Usage: localsites serve | list | import | start ID | stop ID | logs ID | quit")
	}
	if args[0] == "serve" {
		flags := flag.NewFlagSet("serve", flag.ContinueOnError)
		port := flags.Int("port", 0, "browser listener port (default 17380)")
		suffix := flags.String("suffix", "localhost", "browser domain suffix")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *port == 0 {
			*port = 17380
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
		return localsites.Serve(ctx, *port, *suffix)
	}
	client, err := localsites.NewClient()
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	switch args[0] {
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
			return errors.New("Provide a project folder with -folder")
		}
		site, err := client.Import(project)
		if err != nil {
			return err
		}
		return encoder.Encode(site)
	case "start", "stop", "logs":
		if len(args) != 2 {
			return fmt.Errorf("Usage: localsites %s ID", args[0])
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return errors.New("Enter a valid project ID")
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
		if args[0] == "stop" {
			action = client.Stop
		}
		site, err := action(id)
		if err != nil {
			return err
		}
		return encoder.Encode(site)
	default:
		return fmt.Errorf("Unknown command %q", args[0])
	}
}
