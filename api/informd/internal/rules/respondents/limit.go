package respondents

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
	clientBurst        = 300
	clientEvery        = time.Second
	formBurst          = 3000
	formEvery          = 50 * time.Millisecond
	sweepEvery         = time.Minute
	copyBurst          = 100
	copyEvery          = 15 * time.Minute
	reportBurst        = 3
	reportEvery        = 10 * time.Minute
	reportsOfForm      = 50
	reportsOfFormEvery = 10 * time.Minute
)

type clientOfForm struct {
	client string
	form   uuid.UUID
}

// Limit holds back a script that fills a form with junk. It's in memory.
type Limit struct {
	mu        sync.Mutex
	clients   *ratelimit.Buckets[clientOfForm]
	forms     *ratelimit.Buckets[uuid.UUID]
	lastSweep time.Time
}

func NewLimit() *Limit {
	return &Limit{
		clients: ratelimit.New[clientOfForm](clientBurst, clientEvery),
		forms:   ratelimit.New[uuid.UUID](formBurst, formEvery),
	}
}

// NewReportLimit is for reports of bad forms.
func NewReportLimit() *Limit {
	return &Limit{
		clients: ratelimit.New[clientOfForm](reportBurst, reportEvery),
		forms:   ratelimit.New[uuid.UUID](reportsOfForm, reportsOfFormEvery),
	}
}

// NewCopyLimit is for the copies a form sends by email, which come out of what
// all of Informd can send in a month.
func NewCopyLimit() *Limit {
	return &Limit{forms: ratelimit.New[uuid.UUID](copyBurst, copyEvery)}
}

// Take counts one more for a form, false when there were too many.
func (l *Limit) Take(ctx context.Context, formID uuid.UUID) bool { return l.take(ctx, formID, true) }

func (l *Limit) take(ctx context.Context, formID uuid.UUID, byClient bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastSweep) >= sweepEvery {
		l.lastSweep = now
		if l.clients != nil {
			l.clients.Sweep(now)
		}
		l.forms.Sweep(now)
	}
	// Our own website doesn't say who it calls for: then only the form counts.
	client := httpserver.ClientFrom(ctx).Address("")
	if byClient && client != "" && l.clients != nil && !l.clients.Take(clientOfForm{client, formID}, now) {
		return false
	}
	return l.forms.Take(formID, now)
}
