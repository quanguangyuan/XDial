package main

import (
	"net"
	"strings"
)

// Never suggest a sample server or an inactive, certificate-unsafe line.
func (c catalog) accountServer(sample bool) string {
	if !sample {
		if l := c.selected(); l.usable() && validVPNServer(l.server) {
			return l.server
		}
	}
	return ""
}

func loginEndpoint(server string) (host, address string, ok bool) {
	if !validVPNServer(server) {
		return "", "", false
	}
	host, port, explicit := strings.Cut(server, ":")
	if !explicit {
		port = "443"
	}
	return host, net.JoinHostPort(host, port), true
}

const accountTop = 377

func accountHit(x, y int) bool { return x >= 16 && x < 344 && y >= accountTop && y < accountTop+56 }
