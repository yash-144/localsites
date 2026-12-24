package localsites

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"time"
)

type Client struct{ http *http.Client }

func NewClient() (*Client, error) {
	dir, err := DataDir()
	if err != nil {
		return nil, err
	}
	socket := filepath.Join(dir, "launcher.sock")
	dialer := &net.Dialer{Timeout: time.Second}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "unix", socket)
	}}
	return &Client{http: &http.Client{Timeout: 6 * time.Second, Transport: transport}}, nil
}

func (c *Client) List() ([]Site, error) {
	var sites []Site
	err := c.request("GET", "/projects", nil, &sites)
	return sites, err
}

func (c *Client) DevServers(refresh bool) ([]DevServer, error) {
	path := "/dev-servers"
	if refresh {
		path += "?refresh=1"
	}
	var servers []DevServer
	err := c.request("GET", path, nil, &servers)
	return servers, err
}

func (c *Client) StopDevServer(id string) error {
	var accepted bool
	return c.request("POST", "/dev-servers/stop", id, &accepted)
}

func (c *Client) ExcludedPorts() ([]int, error) {
	var ports []int
	err := c.request("GET", "/excluded-ports", nil, &ports)
	return ports, err
}

func (c *Client) SetExcludedPorts(ports []int) ([]int, error) {
	if ports == nil {
		ports = []int{}
	}
	var saved []int
	err := c.request("PUT", "/excluded-ports", ports, &saved)
	return saved, err
}

func (c *Client) Import(project Project) (Site, error) {
	var site Site
	err := c.request("POST", "/projects", project, &site)
	return site, err
}

func (c *Client) AddressPattern() (string, error) {
	var pattern string
	err := c.request("GET", "/address-pattern", nil, &pattern)
	return pattern, err
}

func (c *Client) UpdateStartup(id int64, settings StartupSettings) (Site, error) {
	var site Site
	err := c.request("PUT", fmt.Sprintf("/projects/%d", id), settings, &site)
	return site, err
}

func (c *Client) Start(id int64) (Site, error) {
	var site Site
	err := c.request("POST", fmt.Sprintf("/projects/%d/start", id), nil, &site)
	return site, err
}

func (c *Client) Stop(id int64) (Site, error) {
	var site Site
	err := c.request("POST", fmt.Sprintf("/projects/%d/stop", id), nil, &site)
	return site, err
}

func (c *Client) Restart(id int64, force bool) (Site, error) {
	action := "restart"
	if force {
		action = "force-restart"
	}
	var site Site
	err := c.request("POST", fmt.Sprintf("/projects/%d/%s", id, action), nil, &site)
	return site, err
}

func (c *Client) Remove(id int64) error {
	var removed bool
	return c.request("DELETE", fmt.Sprintf("/projects/%d", id), nil, &removed)
}

// Version reports which control API the running launcher speaks. Launchers
// older than the version endpoint return an error.
func (c *Client) Version() (int, error) {
	var version int
	err := c.request("GET", "/version", nil, &version)
	return version, err
}

func (c *Client) Logs(id int64) (string, error) {
	var logs string
	err := c.request("GET", fmt.Sprintf("/projects/%d/logs", id), nil, &logs)
	return logs, err
}

func (c *Client) Shutdown() error {
	var accepted bool
	return c.request("POST", "/shutdown", nil, &accepted)
}

func (c *Client) request(method, path string, input, output any) error {
	var body []byte
	if input != nil {
		var err error
		body, err = json.Marshal(input)
		if err != nil {
			return err
		}
	}
	request, err := http.NewRequest(method, "http://localsites"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return errors.New("The Local Sites launcher is unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		var failure map[string]string
		if err := json.NewDecoder(response.Body).Decode(&failure); err == nil && failure["error"] != "" {
			return errors.New(failure["error"])
		}
		return fmt.Errorf("Local Sites request failed (%d)", response.StatusCode)
	}
	return json.NewDecoder(response.Body).Decode(output)
}
