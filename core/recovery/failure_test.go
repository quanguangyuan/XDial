package recovery

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"testing"
)

func dialFailure(errno syscall.Errno) error {
	// Same chain sslcon returns through engine and libbox on Android.
	return fmt.Errorf("anyconnect dial: %w", fmt.Errorf("AnyConnect connect: %w",
		&net.OpError{Op: "dial", Net: "tcp4", Err: os.NewSyscallError("connect", errno)}))
}

func TestIsTransientClassifiesSocketFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"aborted dial has no shared retry override", dialFailure(syscall.ECONNABORTED), false},
		{"connection reset", dialFailure(syscall.ECONNRESET), true},
		{"network unreachable", dialFailure(syscall.ENETUNREACH), true},
		{"deadline", fmt.Errorf("start: %w", context.DeadlineExceeded), true},
		{"permission denied stays terminal", dialFailure(syscall.EACCES), false},
		{"canceled stays terminal", fmt.Errorf("start: %w", context.Canceled), false},
		{"untyped string stays terminal", errors.New("software caused connection abort"), false},
		{"nil", nil, false},
	} {
		if got := IsTransient(tc.err); got != tc.want {
			t.Errorf("%s: IsTransient(%v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}
}
