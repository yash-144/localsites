package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"localsites/internal/localsites"
	"localsites/internal/routing"
)

func configureProject(command string, args []string) error {
	flags := flag.NewFlagSet("localsites "+command, flag.ContinueOnError)
	var settings localsites.StartupSettings
	flags.StringVar(&settings.Folder, "folder", "", "project folder")
	flags.StringVar(&settings.Command, "command", "", "startup command")
	flags.StringVar(&settings.URL, "url", "", "local HTTP address")
	var name string
	if command == "import" {
		flags.StringVar(&name, "name", "", "project name (defaults to the folder name)")
		flags.Usage = func() {
			fmt.Fprintln(flags.Output(), "Usage: localsites import [OPTIONS] [FOLDER]")
			flags.PrintDefaults()
		}
	} else {
		flags.Usage = func() {
			fmt.Fprintln(flags.Output(), "Usage: localsites edit NAME [--folder FOLDER] [--command COMMAND] [--url URL]")
			flags.PrintDefaults()
		}
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			name, args = args[0], args[1:]
		}
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	provided := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { provided[f.Name] = true })
	if command == "edit" {
		if name == "" || flags.NArg() != 0 || flags.NFlag() == 0 {
			return errors.New("Usage: localsites edit NAME [--folder FOLDER] [--command COMMAND] [--url URL]")
		}
		return editProject(name, settings, provided)
	}
	if flags.NArg() > 1 || flags.NArg() == 1 && provided["folder"] {
		return errors.New("Usage: localsites import [OPTIONS] [FOLDER]")
	}
	if flags.NArg() == 1 {
		settings.Folder = flags.Arg(0)
	}
	return importProject(name, settings)
}

func importProject(name string, settings localsites.StartupSettings) error {
	folder, err := filepath.Abs(settings.Folder)
	if err != nil {
		return err
	}
	found := localsites.Detect(folder)
	if settings.Command == "" {
		settings.Command = found.Command
	}
	if settings.URL == "" {
		settings.URL = found.URL
	}
	if settings.Command == "" || settings.URL == "" {
		return errors.New("Couldn't tell how this project starts. Specify the startup command and local URL:\n  localsites import --command \"npm run dev\" --url http://localhost:3000")
	}
	client, _, err := connect()
	if err != nil {
		return err
	}
	site, err := client.Import(localsites.Project{Name: name, Folder: folder, Command: settings.Command, URL: settings.URL})
	if err != nil {
		return err
	}
	fmt.Printf("%s  %s\n", strings.TrimPrefix(site.Address, "http://"), site.Command)
	if strings.HasSuffix(site.Address, "."+routing.Domain) && !site.Opened {
		fmt.Printf("\nRun localsites open %s to visit the address once.\n", site.Slug+"."+routing.Domain)
	}
	return nil
}

func editProject(name string, settings localsites.StartupSettings, provided map[string]bool) error {
	client, sites, err := connect()
	if err != nil {
		return err
	}
	site, err := findProject(sites, name)
	if err != nil {
		return err
	}
	if !provided["folder"] {
		settings.Folder = site.Folder
	} else if strings.TrimSpace(settings.Folder) != "" {
		settings.Folder, err = filepath.Abs(settings.Folder)
		if err != nil {
			return err
		}
	}
	if !provided["command"] {
		settings.Command = site.Command
	}
	if !provided["url"] {
		settings.URL = site.URL
	}
	site, err = client.UpdateStartup(site.ID, settings)
	if err != nil {
		return err
	}
	return printJSON(site)
}
