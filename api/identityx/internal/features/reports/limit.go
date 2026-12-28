package reports

import (
	"sync"
	"time"

	"github.com/TrieOH/ts/kit/ratelimit"
)

// Each address sends reportBurst reports, then one more every reportEvery.
const (
	reportBurst = 5
	reportEvery = 10 * time.Minute
	sweepEvery  = time.Minute
)

// limit holds back who floods the admins with reports. Like the login limit
// it's in memory, but nothing turns it off: there may be no bot check.
type limit struct {
	mu        sync.Mutex
	clients   *ratelimit.Buckets[string]
	lastSweep time.Time
}

func newLimit() *limit {
	return &limit{clients: ratelimit.New[string](reportBurst, reportEvery)}
}

func (l *limit) take(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastSweep) >= sweepEvery {
		l.lastSweep = now
		l.clients.Sweep(now)
	}
	return l.clients.Take(client, now)
}
