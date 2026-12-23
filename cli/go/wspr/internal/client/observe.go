package client

import (
	"context"
	"net/http"
	"regexp"
	"time"
)

// Exchange is one request and how it went, without anything it carried.
type Exchange struct {
	Method, Path string
	Status       int
	// RequestID finds the request in the server's logs.
	RequestID string
	Took      time.Duration
	Err       error // no answer
}

type observerKey struct{}

// Observe has every request made with the context reported to report, which
// may be called from several goroutines.
func Observe(ctx context.Context, report func(Exchange)) context.Context {
	return context.WithValue(ctx, observerKey{}, report)
}

// requestID is what a server's ID may look like: the answer may not come from
// WSPR, and this ends up in the user's log.
var requestID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func observed(req *http.Request, res *http.Response, began time.Time, err error) {
	report, ok := req.Context().Value(observerKey{}).(func(Exchange))
	if !ok {
		return
	}
	e := Exchange{Method: req.Method, Path: req.URL.Path, Took: time.Since(began), Err: err}
	if res != nil {
		e.Status = res.StatusCode
		if id := res.Header.Get("X-Request-ID"); requestID.MatchString(id) {
			e.RequestID = id
		}
	}
	report(e)
}
