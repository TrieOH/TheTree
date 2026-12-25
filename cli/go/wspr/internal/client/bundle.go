package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"trieoh.com/wspr/internal/models"
	"trieoh.com/wspr/servicekey"
)

const (
	firstPause  = 250 * time.Millisecond
	longestWait = 2 * time.Second
	// One attempt's share of the wait, so a connection that hangs gets
	// another try.
	attemptTimeout = 15 * time.Second
)

// FetchSecrets gets and opens the bundle of a service key. The key itself is
// never sent. While WSPR can't answer (it may be starting) it tries again
// until patience runs out; a refused key fails at once. waiting is called
// once, on the first failure.
func FetchSecrets(ctx context.Context, base, rawKey string, patience time.Duration, waiting func(error)) (map[string]string, error) {
	key, err := servicekey.Derive(rawKey)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	var last error
	for pause := firstPause; ; pause = min(2*pause, longestWait) {
		bundle, err := fetchBundle(ctx, base, key.Lookup)
		if err == nil {
			return servicekey.Open(key.BundleKey, bundle.KeyID, bundle.Version, bundle.Ciphertext)
		}
		if !worthRetrying(err) {
			return nil, err
		}
		if last == nil {
			waiting(err)
		}
		if ctx.Err() == nil || last == nil {
			last = err // once time is up, the error only says so
		}
		select {
		case <-time.After(pause):
		case <-ctx.Done():
			return nil, fmt.Errorf("gave up on %s after %s: %w", base, patience, last)
		}
	}
}

func fetchBundle(ctx context.Context, base, lookup string) (*models.Bundle, error) {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	var bundle models.Bundle
	err := send(ctx, http.MethodGet, base+"/bundle", http.Header{"X-Api-Key": {lookup}}, http.NoBody, &bundle)
	return &bundle, err
}

// worthRetrying is whether waiting could help: WSPR couldn't be reached, is
// overloaded, or failed.
func worthRetrying(err error) bool {
	p, answered := errors.AsType[*ProblemError](err)
	return !answered || p.Status == http.StatusTooManyRequests || p.Status >= http.StatusInternalServerError
}
