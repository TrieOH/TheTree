package authn

import (
	"context"
	"time"

	"IdentityX/gen/errs"
	"lib/crypto"
)

const (
	// passwordsAtOnce is how many passwords are hashed or checked together.
	// Each takes 19 MiB of the container's 256 (one from before that setting,
	// 128), and all the CPU it can get. The container has 1/16 of a CPU, so
	// two at once finish later than one after the other.
	passwordsAtOnce = 1
	// passwordWait is how long one waits for its turn before the caller is
	// told to retry.
	passwordWait = 10 * time.Second
)

// passwordQueue makes passwords take turns, first come first served.
type passwordQueue struct {
	turns chan struct{}
}

func newPasswordQueue() *passwordQueue {
	return &passwordQueue{turns: make(chan struct{}, passwordsAtOnce)}
}

// enter waits for a turn. Call leave when the password work is done.
func (q *passwordQueue) enter(ctx context.Context) (leave func(), err error) {
	timer := time.NewTimer(passwordWait)
	defer timer.Stop()
	select {
	case q.turns <- struct{}{}:
		return func() { <-q.turns }, nil
	case <-timer.C:
		return nil, errs.ErrPasswordQueueFull
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (q *passwordQueue) hash(ctx context.Context, password string) (string, error) {
	leave, err := q.enter(ctx)
	if err != nil {
		return "", err
	}
	defer leave()
	return crypto.Hash(password, crypto.Default)
}

// verify reports whether password is the one encoded was made from. An error
// means it was not checked.
func (q *passwordQueue) verify(ctx context.Context, password, encoded string) (bool, error) {
	leave, err := q.enter(ctx)
	if err != nil {
		return false, err
	}
	defer leave()
	return crypto.Verify(password, encoded) == nil, nil
}
