package verification

import (
	"sync"
	"time"
	"uuid"

	"IdentityX/internal/ratebucket"
)

// Each project sends linkBurst links, then one more every linkEvery: the
// address may be somebody's who never heard of the project.
const (
	linkBurst  = 3
	linkEvery  = 20 * time.Minute
	sweepEvery = time.Minute
)

// linkLimit is in memory, like the login limit.
type linkLimit struct {
	mu        sync.Mutex
	projects  *ratebucket.Buckets[uuid.UUID]
	lastSweep time.Time
}

func newLinkLimit() *linkLimit {
	return &linkLimit{projects: ratebucket.New[uuid.UUID](linkBurst, linkEvery)}
}

func (l *linkLimit) take(projectID uuid.UUID, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= sweepEvery {
		l.lastSweep = now
		l.projects.Sweep(now)
	}
	return l.projects.Take(projectID, now)
}
