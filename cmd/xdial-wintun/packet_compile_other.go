//go:build !windows && !linux

package main

const packetCompiler = false

func compilePacket(raw, dir, name string, dns []string, mtu int, resources map[string]string) (string, error) {
	return "", errPacketRules
}
