//go:build windows || linux

package main

import (
	"encoding/base64"

	"github.com/kafeifei/xdial/core/libbox"
)

// The packet engine is built only for the Windows client and Linux CI, so
// it never enters the Apple or Android Libbox bindings.
const packetCompiler = true

func compilePacket(raw, dir, name string, dns []string, mtu int, resources map[string]string) (string, error) {
	data := make(map[string][]byte)
	for u, encoded := range resources {
		v, e := base64.StdEncoding.DecodeString(encoded)
		if e != nil {
			return "", errPacketRules
		}
		data[u] = v
	}
	generated, e := libbox.CompileWintunPacket(raw, dir, name, mtu, dns, data)
	if e != nil {
		return "", errPacketRules
	}
	return generated, nil
}
