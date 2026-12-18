//go:build windows

package main

import (
	"context"
	"encoding/base64"
	"net"
	"sync"
	"time"

	"github.com/kafeifei/xdial/core/libbox"
	"github.com/kafeifei/xdial/core/subscription"
)

// The packet engine is built only for the Windows client, so it never enters
// another platform's Libbox build.
const packetCompiler = true

// Nil keeps compilation offline: only the bundled employee rules are used.
// The public worker sets it before sign-in, so URL rule sets are fetched
// directly over the original network, once per worker process. Stopping the
// worker cancels ctx and any download in progress.
var packetFetch func(string, int64) ([]byte, error)

func downloadPacketRules(ctx context.Context) {
	dial := (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	var mu sync.Mutex
	cache := make(map[string][]byte)
	packetFetch = func(url string, limit int64) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		if data, ok := cache[url]; ok && int64(len(data)) <= limit {
			return data, nil
		}
		data, e := subscription.FetchStrictBytesWithNetworkContext(ctx, url, limit, net.DefaultResolver.LookupNetIP, dial)
		if e != nil {
			return nil, e
		}
		cache[url] = data
		return data, nil
	}
}

func compilePacket(raw, dir, name string, dns []string, mtu int, resources map[string]string) (string, error) {
	data := make(map[string][]byte)
	for u, encoded := range resources {
		v, e := base64.StdEncoding.DecodeString(encoded)
		if e != nil {
			return "", errPacketRules
		}
		data[u] = v
	}
	generated, e := libbox.CompileWintunPacket(raw, dir, name, mtu, dns, data, packetFetch)
	if e != nil {
		return "", errPacketRules
	}
	return generated, nil
}
