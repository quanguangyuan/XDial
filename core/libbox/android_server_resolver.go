package libbox

import (
	"context"
	"errors"
	"net"
	"strings"
)

// AndroidServerResolver starts an asynchronous lookup on the same non-VPN
// Network used by the session's socket protector. Never use the default network
// while the OS TUN is installed. Only the AnyConnect endpoint uses this bridge.
type AndroidServerResolver interface {
	LookupIPv4(host string, answer *AndroidServerAnswer) AndroidLookupCancel
}

type AndroidLookupCancel interface {
	Cancel()
}

type androidLookupResult struct {
	ips []net.IP
	err error
}

// AndroidServerAnswer belongs to one lookup. A late callback after a timeout
// must never block the platform thread or satisfy a subsequent attempt.
type AndroidServerAnswer struct {
	done chan androidLookupResult
}

func (a *AndroidServerAnswer) finish(result androidLookupResult) {
	select {
	case a.done <- result:
	default:
	}
}

// Success accepts numeric addresses in system order, separated by whitespace.
func (a *AndroidServerAnswer) Success(addresses string) {
	var ips []net.IP
	for _, raw := range strings.Fields(addresses) {
		if ip := net.ParseIP(raw); ip != nil {
			ips = append(ips, ip)
		}
	}
	a.finish(androidLookupResult{ips: ips})
}

// Failure keeps platform exception text and private hostnames out of diagnostics.
func (a *AndroidServerAnswer) Failure(notFound bool) {
	message := "system DNS unavailable"
	if notFound {
		message = "no such host"
	}
	a.finish(androidLookupResult{err: &net.DNSError{Name: "VPN server", Err: message, IsNotFound: notFound, IsTemporary: !notFound}})
}

type androidIPResolver struct{ bound AndroidServerResolver }

func (r androidIPResolver) LookupIP(ctx context.Context, _, host string) ([]net.IP, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// net.ParseIP in the shared resolver does not recognize scoped IPv6 literals.
	if strings.Contains(host, ":") {
		return nil, errors.New("server endpoint is not IPv4")
	}
	if r.bound == nil {
		return nil, errors.New("bound Android resolver unavailable")
	}
	answer := &AndroidServerAnswer{done: make(chan androidLookupResult, 1)}
	request := r.bound.LookupIPv4(host, answer)
	select {
	case result := <-answer.done:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return result.ips, result.err
	case <-ctx.Done():
		if request != nil {
			request.Cancel()
		}
		return nil, ctx.Err()
	}
}

// Startup shares the preparation cancellation hook with Stop. A scenario
// switch already owns a cancellable parent and uses resolveAndroidServerContext.
func (l *Libbox) resolveAndroidServer(server string, resolver AndroidServerResolver) (string, error) {
	l.mu.Lock()
	if l.running || l.startPreparing || l.cleaning {
		l.mu.Unlock()
		return "", errors.New("server lookup requires idle runtime")
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.startPreparing = true
	l.startPreparationCancel = cancel
	l.startPreparationUsers.Add(1)
	l.mu.Unlock()
	defer func() {
		cancel()
		l.mu.Lock()
		l.startPreparing = false
		l.startPreparationCancel = nil
		l.mu.Unlock()
		l.startPreparationUsers.Done()
	}()
	return resolveAndroidServerContext(ctx, server, resolver)
}

func resolveAndroidServerContext(ctx context.Context, server string, resolver AndroidServerResolver) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, serverAddressResolutionTimeout)
	defer cancel()
	return resolveServerIPv4(ctx, androidIPResolver{resolver}, server)
}
