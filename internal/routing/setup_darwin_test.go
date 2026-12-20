package routing

import (
	"net"
	"strings"
	"testing"
)

func TestNamesThePortsOwner(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	if message := portBusy(port).Error(); !strings.HasPrefix(message, "routing.test is already using port "+port) {
		t.Fatal(message)
	}
	listener.Close()
	if message := portBusy(port).Error(); !strings.HasPrefix(message, "Another app") {
		t.Fatal(message)
	}
}
