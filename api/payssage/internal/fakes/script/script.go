// Package script is what a test tells a fake provider to do, and what it can
// look at after. Every fake has one.
package script

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Operation is a call that can be made to fail.
type Operation string

// Request is one call Payssage made, kept so a test can check what was sent.
type Request struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

// Failure is an error answer. AfterDoing makes it an error for something that
// did happen, as two real refunds did. Drop closes the connection without an
// answer, like a timeout.
type Failure struct {
	Status     int
	Message    string
	AfterDoing bool
	Drop       bool
}

type Script[Outcome ~string] struct {
	mu       sync.Mutex
	next     []Outcome
	failures map[Operation][]Failure
	requests []Request
}

// Next sets how the next payments are answered, one each.
func (s *Script[Outcome]) Next(o ...Outcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = append(s.next, o...)
}

// TakeOutcome is the next scripted outcome, or "".
func (s *Script[Outcome]) TakeOutcome() (o Outcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.next) > 0 {
		o, s.next = s.next[0], s.next[1:]
	}
	return o
}

// Fail makes the next calls of op fail, one per failure.
func (s *Script[Outcome]) Fail(op Operation, f ...Failure) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failures == nil {
		s.failures = map[Operation][]Failure{}
	}
	s.failures[op] = append(s.failures[op], f...)
}

// Record keeps a request, and takes the failure a test asked for.
func (s *Script[Outcome]) Record(op Operation, r *http.Request, body map[string]any) (f Failure, failing bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
	if len(s.failures[op]) == 0 {
		return Failure{}, false
	}
	f, s.failures[op] = s.failures[op][0], s.failures[op][1:]
	return f, true
}

// Requests are the calls received so far for a method and path, in order.
func (s *Script[Outcome]) Requests(method, path string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.requests), func(r Request) bool { return r.Method != method || r.Path != path })
}

// Webhook is a signed message, ready to send.
type Webhook struct {
	URL    string
	Header http.Header
	Body   []byte
}

// Post sends a webhook on its own, like the providers do: Payssage's answer to
// the call that caused it doesn't wait for it.
func Post(h Webhook) {
	go func() {
		time.Sleep(200 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(h.Body))
		if err != nil {
			return
		}
		req.Header = h.Header
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
	}()
}
