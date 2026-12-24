package localsites

import (
	"database/sql"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

type Project struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	Folder  string `json:"folder"`
	Command string `json:"command"`
	URL     string `json:"url"`
	LastRun int64  `json:"lastRun"`
	// StartMS is how long the last successful start took, or 0 if unknown.
	StartMS int64 `json:"startMs"`
	// Opened is set once a browser has visited the project's .start address.
	// Browsers search for an unfamiliar ending like .start, but after one visit
	// they treat that name as an address.
	Opened bool `json:"opened"`
}

type Site struct {
	Project
	Address    string `json:"address"`
	State      string `json:"state"`
	Message    string `json:"message,omitempty"`
	External   bool   `json:"external,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
}

type StartupSettings struct {
	Folder  string `json:"folder"`
	Command string `json:"command"`
	URL     string `json:"url"`
}

var domainCharacters = regexp.MustCompile("[^a-z0-9]+")

func DataDir() (string, error) {
	if dir := os.Getenv("LOCAL_SITES_DATA"); dir != "" {
		return filepath.Abs(dir)
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "Local Sites"), err
}

func openRegistry(dir string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "projects.sqlite"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS projects (
		id INTEGER PRIMARY KEY,
		name TEXT COLLATE NOCASE NOT NULL UNIQUE,
		slug TEXT NOT NULL UNIQUE,
		folder TEXT NOT NULL UNIQUE,
		command TEXT NOT NULL,
		url TEXT NOT NULL,
		last_run INTEGER NOT NULL DEFAULT 0,
		start_ms INTEGER NOT NULL DEFAULT 0,
		opened INTEGER NOT NULL DEFAULT 0
	)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS excluded_ports (port INTEGER PRIMARY KEY CHECK (port BETWEEN 1 AND 65535))"); err != nil {
		db.Close()
		return nil, err
	}
	// Registries from earlier versions don't have these columns.
	for _, column := range []string{"start_ms", "opened"} {
		var exists bool
		err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('projects') WHERE name = ?)", column).Scan(&exists)
		if err == nil && !exists {
			_, err = db.Exec("ALTER TABLE projects ADD COLUMN " + column + " INTEGER NOT NULL DEFAULT 0")
		}
		if err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func readExcludedPorts(db *sql.DB) ([]int, error) {
	rows, err := db.Query("SELECT port FROM excluded_ports ORDER BY port")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ports := []int{}
	for rows.Next() {
		var port int
		if err := rows.Scan(&port); err != nil {
			return nil, err
		}
		ports = append(ports, port)
	}
	return ports, rows.Err()
}

func saveExcludedPorts(db *sql.DB, ports []int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM excluded_ports"); err != nil {
		return err
	}
	for _, port := range ports {
		if _, err := tx.Exec("INSERT INTO excluded_ports(port) VALUES (?)", port); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type rowScanner interface{ Scan(...any) error }

const projectColumns = "id, name, slug, folder, command, url, last_run, start_ms, opened"

func readProject(row rowScanner) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.Slug, &p.Folder, &p.Command, &p.URL, &p.LastRun, &p.StartMS, &p.Opened)
	return p, err
}

func addProject(db *sql.DB, p Project) (Project, error) {
	p = Project{Name: p.Name, Folder: p.Folder, Command: p.Command, URL: p.URL}
	settings, err := validateStartup(StartupSettings{Folder: p.Folder, Command: p.Command, URL: p.URL})
	if err != nil {
		return p, err
	}
	p.Folder, p.Command, p.URL = settings.Folder, settings.Command, settings.URL
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		p.Name = filepath.Base(p.Folder)
	}
	if slug := domainCharacters.ReplaceAllString(strings.ToLower(p.Name), "-"); len(slug) > 52 {
		return p, errors.New("Use a shorter project name")
	}
	tx, err := db.Begin()
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	existing, err := readProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE folder = ?", p.Folder))
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	base := strings.Trim(domainCharacters.ReplaceAllString(strings.ToLower(p.Name), "-"), "-")
	if base == "" {
		base = "project"
	}
	name := p.Name
	for number := 1; ; number++ {
		p.Slug = base
		p.Name = name
		if number > 1 {
			suffix := "-" + strconv.Itoa(number)
			p.Slug += suffix
			p.Name += suffix
		}
		var taken int
		if err := tx.QueryRow("SELECT COUNT(*) FROM projects WHERE slug = ? OR name = ?", p.Slug, p.Name).Scan(&taken); err != nil {
			return p, err
		}
		if taken == 0 && p.Slug != WelcomeName {
			break
		}
	}
	result, err := tx.Exec("INSERT INTO projects(name, slug, folder, command, url) VALUES(?, ?, ?, ?, ?)", p.Name, p.Slug, p.Folder, p.Command, p.URL)
	if err != nil {
		return p, err
	}
	p.ID, err = result.LastInsertId()
	if err != nil {
		return p, err
	}
	return p, tx.Commit()
}

func validateStartup(settings StartupSettings) (StartupSettings, error) {
	settings.Folder = strings.TrimSpace(settings.Folder)
	if settings.Folder == "" {
		return settings, errors.New("Choose a project folder")
	}
	folder, err := filepath.Abs(settings.Folder)
	if err != nil {
		return settings, err
	}
	folder, err = filepath.EvalSymlinks(folder)
	if err != nil {
		return settings, errors.New("Choose an existing project folder")
	}
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return settings, errors.New("Choose an existing project folder")
	}
	settings.Folder = folder
	settings.Command = strings.TrimSpace(settings.Command)
	if settings.Command == "" {
		return settings, errors.New("Enter a startup command")
	}
	settings.URL = strings.TrimSpace(settings.URL)
	_, err = projectURL(settings.URL)
	return settings, err
}

func projectURL(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err == nil && u.Scheme == "http" && u.User == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "" {
		ip := net.ParseIP(u.Hostname())
		port, portErr := strconv.Atoi(u.Port())
		if portErr == nil && port > 0 && port <= 65535 && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()) {
			return u, nil
		}
	}
	return nil, errors.New("Enter a local HTTP address with a port, such as http://localhost:3000")
}
