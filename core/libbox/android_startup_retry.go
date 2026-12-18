package libbox

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"syscall"
)

// androidStartupResult applies only to preparation and session start. Android
// can abort sockets on a departed Network before delivering the loss callback.
func androidStartupResult(value string, err error) *StartupResult {
	r := startupResult(value, err)
	if err == nil {
		return r
	}
	var verification *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	if errors.Is(err, context.Canceled) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) ||
		errors.As(err, &verification) || errors.As(err, &unknownAuthority) || errors.As(err, &invalid) || errors.As(err, &hostname) {
		r.Retryable = false
		return r
	}
	if r.Retryable || errors.Is(err, syscall.ECONNABORTED) {
		r.Retryable = true
		return r
	}
	// A session can disappear between a successful dial and publication.
	// Require host evidence of a handover, never match protocol error text.
	if errors.Is(err, errAnyConnectStartupCapabilityLost) {
		r.retryOnNetworkChange = true
		return r
	}
	// Other opaque protocol errors may be credential rejections.
	var op *net.OpError
	var addr *net.AddrError
	var invalidAddr net.InvalidAddrError
	var dns *net.DNSError
	if errors.As(err, &addr) || errors.As(err, &invalidAddr) || errors.As(err, &dns) && dns.IsNotFound {
		return r
	}
	r.retryOnNetworkChange = errors.As(err, &op) && (op.Op == "dial" || op.Op == "read" || op.Op == "write")
	return r
}
