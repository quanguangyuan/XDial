package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"strings"

	"sslcon/auth"
	"sslcon/base"
	"sslcon/session"
)

const (
	loginRejected    = "认证未通过或服务器要求额外验证。没有重试。"
	loginCert        = "无法验证服务器证书，未提交账号密码。"
	loginUnavailable = "无法连接服务器或不支持该登录方式。请核对地址和端口。"
	loginVerified    = "登录验证通过。已结束验证，未建立 VPN 隧道。"
)

// The tray is a standard-user process. Tunnel operations run in a different
// process. Only a single, explicit account dialog may use this transport.
// Stop after authentication: no CSTP CONNECT, TUN, route or token reuse.
func verifyAccount(server, user, password string) string {
	host, addr, ok := loginEndpoint(server)
	if !ok || strings.TrimSpace(user) == "" || password == "" || base.Cfg.InsecureSkipVerify || auth.Conn != nil || session.Sess.CSess != nil {
		return loginUnavailable
	}
	original := auth.Prof
	p := &auth.Profile{StrictLogin: true, Scheme: "https://", Host: server, HostWithPort: addr, DialHostWithPort: addr, TLSServerName: host,
		ComputerName: original.ComputerName, DeviceType: original.DeviceType, PlatformVersion: original.PlatformVersion, UniqueId: original.UniqueId}
	oldConfig := base.Cfg
	base.Cfg = &base.ClientConfig{NoTUN: true, CiscoCompat: true, AgentVersion: "4.10.07062"}
	auth.Prof = p
	defer func() {
		auth.AbortHandshake()
		p.Username, p.Password = "", ""
		auth.Conn, auth.BufR = nil, nil
		auth.WebVpnCookie, session.Sess.SessionToken = "", ""
		auth.Prof, base.Cfg = original, oldConfig
	}()
	if err := auth.InitAuth(); err != nil {
		var cert *tls.CertificateVerificationError
		var unknown x509.UnknownAuthorityError
		if errors.As(err, &cert) || errors.As(err, &unknown) {
			return loginCert
		}
		return loginUnavailable
	}
	p.Username, p.Password = user, password
	if auth.PasswordAuth() != nil || session.Sess.SessionToken == "" {
		return loginRejected
	}
	return loginVerified
}
