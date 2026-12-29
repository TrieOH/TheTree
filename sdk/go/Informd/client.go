// Package informd is the client an app's server uses Informd with: it builds
// and publishes forms, lets the app's people answer them, and reads what they
// answered. It needs an app key, which reaches one organization, namespace or
// group. Keep the key on your server: whoever has it can read every answer.
package informd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// DefaultURL is Informd in production.
const DefaultURL = "https://api.informd.trieoh.com"

const timeout = 30 * time.Second

type Config struct {
	// BaseURL is DefaultURL when it's empty.
	BaseURL string
	// Key is an app key.
	Key string
}

type Client struct {
	http *http.Client
	url  string
	key  string
}

func New(cfg Config) *Client {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultURL
	}
	return &Client{http: &http.Client{Transport: otelhttp.NewTransport(newPooledTransport()), Timeout: timeout}, url: base, key: cfg.Key}
}

// newPooledTransport keeps more idle connections than Go does, so a burst of
// calls doesn't open one each.
func newPooledTransport() http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	t := base.Clone()
	t.MaxIdleConns, t.MaxIdleConnsPerHost = 128, 64
	return t
}

type actingUserCtx struct{}

// ActingFor says which of your users the calls made with the context are for.
// Informd's audit log keeps it, as what your app said.
func ActingFor(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, actingUserCtx{}, userID)
}

// Error is Informd refusing a call.
type Error struct {
	// Status is the HTTP status.
	Status int `json:"status"`
	// Type is the address of the problem's page. Problem is its last part.
	Type   string `json:"type"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// Fields are what is wrong with the request. A question's answer is
	// `answers.` and its ID.
	Fields []FieldError `json:"errors"`
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("informd: %d %s: %s", e.Status, e.Problem(), e.Detail)
}

// Problem names what went wrong, like "form-not-open".
func (e *Error) Problem() string { return e.Type[strings.LastIndex(e.Type, "/")+1:] }

// Is says if err is this problem of Informd's, like "form-not-open".
func Is(err error, problem string) bool {
	e, ok := errors.AsType[*Error](err)
	return ok && e.Problem() == problem
}

func IsNotFound(err error) bool { return Is(err, "not-found") }

// call sends a request and gives the answer's body, for whoever calls it to
// close.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, body any) (io.ReadCloser, error) {
	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("informd: %s %s: %w", method, path, err)
		}
		sent = bytes.NewReader(raw)
	}
	address := c.url + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return nil, fmt.Errorf("informd: %s %s: %w", method, path, err)
	}
	req.Header.Set("X-API-Key", c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user, ok := ctx.Value(actingUserCtx{}).(string); ok {
		req.Header.Set("X-Acting-User", user)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("informd: %s %s: %w", method, path, err)
	}
	if res.StatusCode < http.StatusBadRequest {
		return res.Body, nil
	}
	defer func() { _ = res.Body.Close() }()
	refused := &Error{}
	_ = json.NewDecoder(res.Body).Decode(refused) // it may be no problem of ours
	refused.Status = res.StatusCode
	if refused.Detail == "" {
		refused.Detail = http.StatusText(res.StatusCode)
	}
	return nil, refused
}

// into is a call that answers with JSON.
func into[T any](ctx context.Context, c *Client, method, path string, query url.Values, body any) (*T, error) {
	answer, err := c.call(ctx, method, path, query, body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = answer.Close() }()
	out := new(T)
	err = json.NewDecoder(answer).Decode(out)
	if err != nil {
		return nil, fmt.Errorf("informd: %s %s: %w", method, path, err)
	}
	return out, nil
}

// listOf is a call that answers with a list.
func listOf[T any](ctx context.Context, c *Client, method, path string, query url.Values, body any) ([]T, error) {
	out, err := into[struct {
		Items []T `json:"items"`
	}](ctx, c, method, path, query, body)
	if err != nil {
		return nil, err
	}
	return out.Items, nil
}

// run is a call that answers with nothing.
func (c *Client) run(ctx context.Context, method, path string) error {
	answer, err := c.call(ctx, method, path, nil, nil)
	if err != nil {
		return err
	}
	return answer.Close()
}
