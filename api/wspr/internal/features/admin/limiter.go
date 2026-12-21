package admin

import (
	"context"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/TrieOH/ts/kit/httpserver"
	"golang.org/x/time/rate"
)

const (
	attemptsPerIP   = 10
	attemptEvery    = 12 * time.Second
	freeFailures    = 5
	failuresExpire  = 15 * time.Minute
	slowDown        = 2 * time.Second
	parallelHashing = 2
)

// limiter holds back password guessing. Each address gets a few attempts,
// then one every 12 seconds. The account itself is never locked, or anyone
// could keep the admin out: after some failures every attempt just waits a
// little. Its state is in memory, so each instance counts on its own.
type limiter struct {
	mu          sync.Mutex
	byIP        map[string]*rate.Limiter
	failures    int
	lastFailure time.Time

	// hashing caps password checks running at once: each takes 19 MiB.
	hashing chan struct{}
}

func newLimiter() *limiter {
	return &limiter{byIP: map[string]*rate.Limiter{}, hashing: make(chan struct{}, parallelHashing)}
}

// admit waits until the attempt may check its password, and returns what to
// call when the check is done.
func (l *limiter) admit(ctx context.Context) (done func(), err error) {
	wait, ok := l.take(clientIP(ctx))
	if !ok {
		return nil, httpserver.ErrRateLimited
	}
	select {
	case <-time.After(wait):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case l.hashing <- struct{}{}:
		return func() { <-l.hashing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *limiter) take(ip string) (wait time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, lim := range l.byIP {
		if lim.Tokens() >= attemptsPerIP {
			delete(l.byIP, key) // full again, so the same as a new one
		}
	}
	lim, found := l.byIP[ip]
	if !found {
		lim = rate.NewLimiter(rate.Every(attemptEvery), attemptsPerIP)
		l.byIP[ip] = lim
	}
	if !lim.Allow() {
		return 0, false
	}
	if l.failures >= freeFailures && time.Since(l.lastFailure) < failuresExpire {
		return slowDown, true
	}
	return 0, true
}

func (l *limiter) failed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.lastFailure) >= failuresExpire {
		l.failures = 0
	}
	l.failures++
	l.lastFailure = time.Now()
}

type clientIPKey struct{}

// ClientIP keeps the address the kit resolved (CLIENT_IP_HEADER) for the
// login limit.
func ClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey{}, r.RemoteAddr)))
	})
}

// clientIP is the address to count attempts by. An IPv6 subscriber has a
// whole /64 to pick from, so it counts as one.
func clientIP(ctx context.Context) string {
	addr, _ := ctx.Value(clientIPKey{}).(string)
	ip, err := netip.ParseAddr(addr)
	if err != nil || ip.Is4() {
		return addr
	}
	return netip.PrefixFrom(ip, 64).Masked().String()
}
