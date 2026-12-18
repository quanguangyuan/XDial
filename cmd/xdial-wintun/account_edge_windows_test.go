package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Use a real Edge network process, not a surrogate Go child. Do not connect
// to a website, intercept user traffic, or disable certificate verification.
func TestAccountEdgeLoopbackWindows(t *testing.T) {
	if os.Getenv("XDIAL_EDGE_LAB") != "temporary-host" || os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("hosted Windows lab only")
	}
	exe := edgePath()
	if exe == "" {
		t.Skip("Edge unavailable on this runner")
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	const host = "browser.example.test"
	hello := make(chan struct{}, 1)
	dial := func(_ context.Context, dst string) (net.Conn, error) {
		if dst != host+":443" {
			return nil, errWebPort
		}
		client, peer := net.Pipe()
		go func() {
			defer peer.Close()
			peer.SetDeadline(time.Now().Add(5 * time.Second))
			server := tls.Server(peer, &tls.Config{GetConfigForClient: func(info *tls.ClientHelloInfo) (*tls.Config, error) {
				if info.ServerName == host {
					select {
					case hello <- struct{}{}:
					default:
					}
				}
				return nil, errors.New("synthetic ClientHello check complete")
			}})
			_ = server.Handshake()
		}()
		return client, nil
	}
	proxy, err := startWebProxy(func(c net.Conn) bool { return ownsBrowserSocket(job, c) }, dial)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.close()
	args := edgeTunnelArgs(exe, t.TempDir(), proxy.listener.Addr().String())
	h, err := launchJob(job, append(args, "--headless", "--dump-dom", "https://"+host+"/"))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if status, err := windows.WaitForSingleObject(h, 40000); err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatal("Edge did not finish the isolated check", err)
	}
	select {
	case <-hello:
		t.Log("Edge job admitted on loopback and synthetic TLS ClientHello received")
	default:
		t.Fatal("missing Edge ClientHello via the isolated proxy")
	}
}
