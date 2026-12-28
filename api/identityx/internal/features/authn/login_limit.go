package authn

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"

	"IdentityX/gen/errs"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/ratelimit"
)

// loginLimit holds back password guessing. Only failed logins count, so any
// number of people can sign in from one address. The numbers:
//
//   - one address on one account: 10 failures, then one more every 30 seconds;
//   - one address on all accounts: 50 failures, then one more every 5 seconds;
//   - one account from all addresses: after 20 failures every login waits 2
//     seconds, until 15 minutes pass without one.
//
// The account is never locked, or anyone could keep its owner out: a stranger
// only runs out of their own attempts, and makes the owner wait 2 seconds.
//
// An email with no account counts the same, so the limit doesn't tell which
// emails exist. The state is in memory, so each instance counts on its own
// and a restart forgets it.
type loginLimit struct {
	mu        sync.Mutex
	onAccount *ratelimit.Buckets[clientAccount]
	onAny     *ratelimit.Buckets[string]
	failures  map[account]failures
	// reported is when a refusal was last reported (see report).
	reported  map[clientAccount]time.Time
	lastSweep time.Time
}

const (
	slowAfter      = 20
	slowDown       = 2 * time.Second
	failuresExpire = 15 * time.Minute
	sweepEvery     = time.Minute
	reportEvery    = 15 * time.Minute

	refusedLookupTimeout = 5 * time.Second
)

// account is what a login names: an email of a project, or of IdentityX
// itself when project is zero. It may not exist.
type account struct {
	project uuid.UUID
	email   string
}

type clientAccount struct {
	account

	client string
}

type failures struct {
	count int
	last  time.Time
}

func newLoginLimit() *loginLimit {
	return &loginLimit{
		onAccount: ratelimit.New[clientAccount](10, 30*time.Second),
		onAny:     ratelimit.New[string](50, 5*time.Second),
		failures:  map[account]failures{},
		reported:  map[clientAccount]time.Time{},
	}
}

// admit waits until the login may check its password. Call done with the
// login's result. The attempt is taken before the check and given back
// unless the login failed, so logins sent all at once can't slip past.
func (l *loginLimit) admit(ctx context.Context, client string, acc account) (done func(error), err error) {
	key := clientAccount{client: client, account: acc}
	wait, ok := l.take(key)
	if !ok {
		return nil, httpserver.ErrRateLimited
	}
	done = func(err error) { l.done(key, err) }
	if wait == 0 {
		return done, nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return done, nil
	case <-ctx.Done():
		done(ctx.Err())
		return nil, ctx.Err()
	}
}

func (l *loginLimit) take(key clientAccount) (wait time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweep(now)
	if !l.onAccount.Take(key, now) {
		return 0, false
	}
	if !l.onAny.Take(key.client, now) {
		l.onAccount.GiveBack(key, now)
		return 0, false
	}
	f := l.failures[key.account]
	if f.count >= slowAfter && now.Sub(f.last) < failuresExpire {
		return slowDown, true
	}
	return 0, true
}

// report says whether a login just refused should be recorded, so that
// sending more of them doesn't fill the audit log. An address that ran out
// on one account is recorded once per reportEvery for that account. One that
// ran out on all accounts is recorded once per reportEvery, whatever
// accounts it names. Running out takes failures that were recorded
// themselves, so refusals never outnumber them.
func (l *loginLimit) report(client string, acc account) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	key := clientAccount{client: client, account: acc}
	if l.onAccount.Left(key, now) >= 1 {
		key.account = account{}
	}
	last, ok := l.reported[key]
	if ok && now.Sub(last) < reportEvery {
		return false
	}
	l.reported[key] = now
	return true
}

func (l *loginLimit) done(key clientAccount, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !errors.Is(err, errs.ErrInvalidCredentials) {
		l.onAccount.GiveBack(key, now)
		l.onAny.GiveBack(key.client, now)
		return
	}
	f := l.failures[key.account]
	if now.Sub(f.last) >= failuresExpire {
		f.count = 0
	}
	l.failures[key.account] = failures{count: f.count + 1, last: now}
}

// sweep drops what no longer changes an answer, so the maps hold only
// recent failures.
func (l *loginLimit) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < sweepEvery {
		return
	}
	l.lastSweep = now
	l.onAccount.Sweep(now)
	l.onAny.Sweep(now)
	for acc, f := range l.failures {
		if now.Sub(f.last) >= failuresExpire {
			delete(l.failures, acc)
		}
	}
	for key, at := range l.reported {
		if now.Sub(at) >= reportEvery {
			delete(l.reported, key)
		}
	}
}
