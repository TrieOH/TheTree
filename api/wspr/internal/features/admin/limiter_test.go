package admin

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func from(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// attempt reports how long an attempt was held back before its check.
func attempt(t *testing.T, l *limiter, ip string) (time.Duration, error) {
	t.Helper()
	start := time.Now()
	done, err := l.admit(from(t.Context(), ip))
	if err == nil {
		done()
	}
	return time.Since(start), err
}

func TestAnAddressRunsOutOfAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter()
		for range attemptsPerIP {
			_, err := attempt(t, l, "203.0.113.7")
			require.NoError(t, err)
		}
		_, err := attempt(t, l, "203.0.113.7")
		require.ErrorIs(t, err, httpserver.ErrRateLimited)

		_, err = attempt(t, l, "198.51.100.1")
		require.NoError(t, err, "another address isn't affected")

		time.Sleep(attemptEvery)
		_, err = attempt(t, l, "203.0.113.7")
		require.NoError(t, err)
		_, err = attempt(t, l, "203.0.113.7")
		require.ErrorIs(t, err, httpserver.ErrRateLimited)
	})
}

func TestFailuresSlowTheAccountButNeverLockIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter()
		for range 1000 {
			l.failed()
		}
		waited, err := attempt(t, l, "198.51.100.1")
		require.NoError(t, err, "the real admin still gets in")
		assert.Equal(t, slowDown, waited)

		time.Sleep(failuresExpire)
		waited, err = attempt(t, l, "198.51.100.1")
		require.NoError(t, err)
		assert.Zero(t, waited)

		l.failed()
		waited, _ = attempt(t, l, "198.51.100.1")
		assert.Zero(t, waited, "old failures don't count again")
	})
}

func TestOnlyAFewChecksRunAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter()
		for range parallelHashing {
			_, err := l.admit(from(t.Context(), "203.0.113.7"))
			require.NoError(t, err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := l.admit(from(ctx, "198.51.100.1"))
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func TestClientIPGroupsAnIPv6Subscriber(t *testing.T) {
	a := clientIP(from(t.Context(), "2001:db8:1:2:aaaa::1"))
	b := clientIP(from(t.Context(), "2001:db8:1:2:bbbb::9"))
	other := clientIP(from(t.Context(), "2001:db8:1:3::1"))
	assert.Equal(t, a, b)
	assert.NotEqual(t, a, other)
	assert.Equal(t, "203.0.113.7", clientIP(from(t.Context(), "203.0.113.7")))
}
