package authn

import (
	"context"
	"sync"
	"time"

	"IdentityX/gen/errs"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/telemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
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
	start := time.Now()
	timer := time.NewTimer(passwordWait)
	defer timer.Stop()
	select {
	case q.turns <- struct{}{}:
		recordPasswordWait(ctx, start, "turn")
		return func() { <-q.turns }, nil
	case <-timer.C:
		recordPasswordWait(ctx, start, "told to retry")
		return nil, errs.ErrPasswordQueueFull
	case <-ctx.Done():
		recordPasswordWait(ctx, start, "left")
		return nil, ctx.Err()
	}
}

var passwordWaits = sync.OnceValues(func() (metric.Float64Histogram, error) {
	return otel.Meter("identityx/authn").Float64Histogram("password_wait_seconds",
		metric.WithDescription("Time a password waited for its turn to be hashed or checked, by how the wait ended."),
		metric.WithExplicitBucketBoundaries(0.01, 0.1, 0.5, 1, 3, passwordWait.Seconds()))
})

// recordPasswordWait measures a wait that began at start and ended with a turn,
// with the caller told to retry, or with the caller gone.
func recordPasswordWait(ctx context.Context, start time.Time, end string) {
	waits, err := passwordWaits()
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "password wait not measured", telemetry.Err(err))
		return
	}
	waits.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attribute.String("end", end)))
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
