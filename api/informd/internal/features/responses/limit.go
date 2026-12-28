package responses

import (
	"context"
	"sync"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/ratelimit"
)

// How many responses a form takes. They are high on purpose: a whole room
// answers at once, all from the same address.
const (
	clientBurst = 300
	clientEvery = time.Second
	formBurst   = 3000
	formEvery   = 50 * time.Millisecond
	sweepEvery  = time.Minute
)

type clientOfForm struct {
	client string
	form   uuid.UUID
}

// limit holds back a script that fills a form with junk. It's in memory.
type limit struct {
	mu        sync.Mutex
	clients   *ratelimit.Buckets[clientOfForm]
	forms     *ratelimit.Buckets[uuid.UUID]
	lastSweep time.Time
}

func newLimit() *limit {
	return &limit{
		clients: ratelimit.New[clientOfForm](clientBurst, clientEvery),
		forms:   ratelimit.New[uuid.UUID](formBurst, formEvery),
	}
}

func (l *limit) take(ctx context.Context, formID uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastSweep) >= sweepEvery {
		l.lastSweep = now
		l.clients.Sweep(now)
		l.forms.Sweep(now)
	}
	// Our own website doesn't say who it calls for: then only the form counts.
	client := httpserver.ClientFrom(ctx).Address("")
	if client != "" && !l.clients.Take(clientOfForm{client, formID}, now) {
		return false
	}
	return l.forms.Take(formID, now)
}
