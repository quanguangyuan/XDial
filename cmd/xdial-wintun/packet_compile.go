//go:build windows || linux

package main

import (
	"encoding/base64"
	"sync"

	"github.com/kafeifei/xdial/core/libbox"
	"github.com/kafeifei/xdial/core/subscription"
)

// The packet engine is built only for the Windows client and Linux CI, so
// it never enters the Apple or Android Libbox bindings.
const packetCompiler = true

// Nil keeps compilation offline: only the bundled employee rules are used.
// The public worker sets it before sign-in, so URL rule sets are fetched
// directly over the original network, once per worker process.
var packetFetch func(string, int64) ([]byte, error)

func downloadPacketRules() {
	var mu sync.Mutex
	cache := make(map[string][]byte)
	packetFetch = func(url string, limit int64) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		if data, ok := cache[url]; ok && int64(len(data)) <= limit {
			return data, nil
		}
		data, e := subscription.FetchStrictBytes(url, limit)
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
