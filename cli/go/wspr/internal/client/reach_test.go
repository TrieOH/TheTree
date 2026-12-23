package client

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnreachableInPlainWords(t *testing.T) {
	err := Client{URL: "http://127.0.0.1:1"}.Call(t.Context(), http.MethodGet, "/me", nil, nil)
	require.EqualError(t, err, "couldn't reach http://127.0.0.1:1: connection refused")

	for want, cause := range map[string]error{
		"no such host":               &net.DNSError{Err: "no such host", Name: "wspr.example.com", Server: "1.1.1.1:53"},
		"it took too long to answer": context.DeadlineExceeded,
		"something else":             errors.New("something else"),
	} {
		require.Equal(t, want, reason(&url.Error{Op: "Get", URL: "https://wspr.example.com/me", Err: cause}))
	}
	require.ErrorIs(t, &UnreachableError{"x", &url.Error{Err: context.Canceled}}, context.Canceled)
}
