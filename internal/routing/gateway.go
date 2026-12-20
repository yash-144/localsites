package routing

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/miekg/dns"
)

const (
	Domain         = "start"
	ProjectPort    = 17380
	DNSPort        = 17453
	HealthHost     = "local-sites.start"
	HealthPath     = "/.local-sites-router"
	LauncherPath   = "/.local-sites-launcher"
	LauncherMarker = "local-sites-launcher-v1"
	routerMarker   = "local-sites-router-v1"
)

var projectLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func DNS(w dns.ResponseWriter, request *dns.Msg) {
	reply := new(dns.Msg)
	reply.SetReply(request)
	reply.Authoritative = true
	if len(request.Question) != 1 || request.Opcode != dns.OpcodeQuery {
		reply.Rcode = dns.RcodeFormatError
		_ = w.WriteMsg(reply)
		return
	}
	question := request.Question[0]
	name := strings.ToLower(question.Name)
	if question.Qclass != dns.ClassINET || name == Domain+"." || !strings.HasSuffix(name, "."+Domain+".") {
		reply.Rcode = dns.RcodeRefused
		_ = w.WriteMsg(reply)
		return
	}
	header := dns.RR_Header{Name: question.Name, Rrtype: question.Qtype, Class: dns.ClassINET, Ttl: 5}
	switch question.Qtype {
	case dns.TypeA:
		reply.Answer = []dns.RR{&dns.A{Hdr: header, A: net.IPv4(127, 0, 0, 1)}}
	case dns.TypeAAAA:
		reply.Answer = []dns.RR{&dns.AAAA{Hdr: header, AAAA: net.IPv6loopback}}
	}
	_ = w.WriteMsg(reply)
}

func Gateway(target *url.URL) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			label, _ := gatewayLabel(r.In.Host)
			_, port, _ := net.SplitHostPort(target.Host)
			r.Out.Host = net.JoinHostPort(label+".localhost", port)
		},
		Transport: &http.Transport{ResponseHeaderTimeout: 4 * time.Second},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			gatewayMessage(w, http.StatusServiceUnavailable, "Local Sites is unavailable", "Open the desktop app and try again.")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		label, ok := gatewayLabel(r.Host)
		if !ok {
			gatewayMessage(w, http.StatusNotFound, "Unknown local domain", "Check the address or open a project from Local Sites.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if label+".start" == HealthHost && r.URL.Path == HealthPath {
			_, _ = io.WriteString(w, routerMarker)
			return
		}
		if !launcherReady(target) {
			gatewayMessage(w, http.StatusServiceUnavailable, "Local Sites is unavailable", "Open the desktop app and try again.")
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func gatewayLabel(host string) (string, bool) {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	label, ok := strings.CutSuffix(strings.ToLower(strings.TrimSuffix(host, ".")), "."+Domain)
	return label, ok && projectLabel.MatchString(label)
}

var checkClient = &http.Client{
	Timeout:       550 * time.Millisecond,
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func launcherReady(target *url.URL) bool {
	_, port, _ := net.SplitHostPort(target.Host)
	return checkResponse(target.String()+LauncherPath, net.JoinHostPort("local-sites.localhost", port), LauncherMarker)
}

func Healthy() bool {
	return checkResponse("http://127.0.0.1"+HealthPath, HealthHost, routerMarker)
}

func checkResponse(address, host, expected string) bool {
	request, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return false
	}
	request.Host = host
	response, err := checkClient.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 128))
	return err == nil && response.StatusCode == http.StatusOK && string(body) == expected
}

func Target() *url.URL {
	return &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(ProjectPort))}
}

// The title and message are fixed strings from the gateway, never request input.
func gatewayMessage(w http.ResponseWriter, status int, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>%s · Local Sites</title><style>:root{color-scheme:light dark;font:15px/1.5 system-ui}main{max-width:36rem;margin:4rem auto;padding:0 1.25rem}h1{font-size:1.5rem}</style><main><h1>%s</h1><p>%s</p></main></html>`, title, title, message)
}
