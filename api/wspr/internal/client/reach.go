package client

import (
	"context"
	"errors"
	"net"
	"net/url"
	"syscall"
)

// unreachableError is no answer from the WSPR at base, without the words only
// a programmer knows.
type unreachableError struct {
	base string
	err  error
}

func (e *unreachableError) Error() string { return "couldn't reach " + e.base + ": " + reason(e.err) }
func (e *unreachableError) Unwrap() error { return e.err }

// reason is the part of a network error that says what happened. One it
// doesn't know stays whole, but for the request it names.
func reason(err error) string {
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		return errno.Error()
	}
	if dns, ok := errors.AsType[*net.DNSError](err); ok {
		return dns.Err
	}
	timeout, ok := errors.AsType[net.Error](err)
	if errors.Is(err, context.DeadlineExceeded) || (ok && timeout.Timeout()) {
		return "it took too long to answer"
	}
	if request, ok := errors.AsType[*url.Error](err); ok {
		return request.Err.Error()
	}
	return err.Error()
}
