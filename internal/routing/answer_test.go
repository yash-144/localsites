package routing

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	for range 100 {
		if check() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestAnswersOnlyWhileWanted(t *testing.T) {
	launcher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == LauncherPath {
			_, _ = io.WriteString(w, LauncherMarker)
			return
		}
		_, _ = io.WriteString(w, r.Host+r.URL.Path)
	}))
	defer launcher.Close()
	target, _ := url.Parse(launcher.URL)
	lookups, web := freeAddress(t), freeAddress(t)

	visit := func(host string) (string, int) {
		request, _ := http.NewRequest("GET", "http://"+web+"/page", nil)
		request.Host = host
		response, err := (&http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(request)
		if err != nil {
			return "", 0
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return string(body), response.StatusCode
	}

	// Another program has the port first, as a local web server might.
	blocker, err := net.Listen("tcp", web)
	if err != nil {
		t.Fatal(err)
	}
	var wanted atomic.Bool
	wanted.Store(true)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		keepAnswering(ctx, 20*time.Millisecond, wanted.Load, func() (io.Closer, error) {
			return answerAddresses(lookups, []string{web, "256.0.0.1:1"}, target)
		})
		close(stopped)
	}()
	time.Sleep(100 * time.Millisecond)
	blocker.Close()

	_, port, _ := net.SplitHostPort(target.Host)
	eventually(t, "didn't take over once the port was free", func() bool {
		body, _ := visit("my-app.start")
		return body == "my-app.localhost:"+port+"/page"
	})
	if _, code := visit("example.com"); code != http.StatusNotFound {
		t.Fatalf("answered for another site: %d", code)
	}
	for _, network := range []string{"udp", "tcp"} {
		query := new(dns.Msg)
		query.SetQuestion("my-app.start.", dns.TypeA)
		reply, _, err := (&dns.Client{Net: network}).Exchange(query, lookups)
		if err != nil || len(reply.Answer) != 1 {
			t.Fatalf("%s lookup: %v, %v", network, reply, err)
		}
	}

	wanted.Store(false)
	eventually(t, "kept answering after addresses were turned off", func() bool { _, code := visit("my-app.start"); return code == 0 })
	wanted.Store(true)
	eventually(t, "didn't start again", func() bool { _, code := visit("my-app.start"); return code == http.StatusOK })
	cancel()
	<-stopped
	if _, code := visit("my-app.start"); code != 0 {
		t.Fatal("kept answering after the launcher stopped")
	}
}

func TestKeepsTryingAfterAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var tries atomic.Int32
	go keepAnswering(ctx, time.Millisecond, func() bool { return true }, func() (io.Closer, error) {
		tries.Add(1)
		return nil, errors.New("busy")
	})
	eventually(t, "gave up", func() bool { return tries.Load() > 3 })
}
