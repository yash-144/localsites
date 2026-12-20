package main

/*
#include <launch.h>
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/miekg/dns"
	"localsites/internal/routing"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("Usage: localsites-router enable | disable | serve")
	}
	switch os.Args[1] {
	case "enable":
		return routing.Install()
	case "disable":
		return routing.Remove()
	case "serve":
		return serve()
	default:
		return errors.New("Unknown routing command")
	}
}

func serve() error {
	httpFiles, err := activate("http")
	if err != nil {
		return err
	}
	udpFiles, err := activate("dns-udp")
	if err != nil {
		return err
	}
	tcpFiles, err := activate("dns-tcp")
	if err != nil {
		return err
	}
	defer closeFiles(httpFiles)
	defer closeFiles(udpFiles)
	defer closeFiles(tcpFiles)

	replies := make(chan error, len(httpFiles)+len(udpFiles)+len(tcpFiles))
	web := &http.Server{Handler: routing.Gateway(routing.Target()), ReadHeaderTimeout: 3 * time.Second}
	for _, file := range httpFiles {
		listener, err := net.FileListener(file)
		if err != nil {
			return err
		}
		go func() { replies <- web.Serve(listener) }()
	}
	handler := dns.HandlerFunc(routing.DNS)
	for _, file := range udpFiles {
		conn, err := net.FilePacketConn(file)
		if err != nil {
			return err
		}
		server := &dns.Server{PacketConn: conn, Handler: handler}
		go func() { replies <- server.ActivateAndServe() }()
	}
	for _, file := range tcpFiles {
		listener, err := net.FileListener(file)
		if err != nil {
			return err
		}
		server := &dns.Server{Listener: listener, Handler: handler}
		go func() { replies <- server.ActivateAndServe() }()
	}
	return <-replies
}

func activate(name string) ([]*os.File, error) {
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var values *C.int
	var count C.size_t
	result := C.launch_activate_socket(key, &values, &count)
	if result != 0 {
		return nil, fmt.Errorf("%s socket: %w", name, syscall.Errno(result))
	}
	defer C.free(unsafe.Pointer(values))
	if count == 0 {
		return nil, fmt.Errorf("launchd did not provide a %s socket", name)
	}
	files := make([]*os.File, 0, count)
	for _, value := range unsafe.Slice(values, int(count)) {
		files = append(files, os.NewFile(uintptr(value), name))
	}
	return files, nil
}

func closeFiles(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}
