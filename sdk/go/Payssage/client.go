package payssage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"resty.dev/v3"
)

type Config struct {
	BaseURL string
	APIKey  string
}

type Client struct {
	http *resty.Client
}

func New(cfg Config) *Client {
	// Clone DefaultTransport with a larger per-host idle pool: Go's default
	// MaxIdleConnsPerHost is 2, which discards idle keep-alive sockets under
	// concurrent bursts to Payssage. otelhttp.NewTransport injects traceparent
	// from the request context so calls join the caller's distributed trace.
	return &Client{
		http: resty.NewWithClient(&http.Client{Transport: otelhttp.NewTransport(newPooledTransport())}).
			SetBaseURL(strings.TrimRight(cfg.BaseURL, "/")).
			SetTimeout(15*time.Second).
			SetHeader("Accept", "application/json").
			SetHeader("X-API-Key", cfg.APIKey),
	}
}

func (c *Client) Close() error {
	return c.http.Close()
}

type actingUserCtx struct{}

// ActingFor says which of your users the calls made with the context are for.
// Payssage's audit log keeps it.
func ActingFor(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, actingUserCtx{}, userID)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	req := c.http.R().SetContext(ctx).SetResponseExpectContentType("application/json")
	if user, ok := ctx.Value(actingUserCtx{}).(string); ok {
		req.SetHeader("X-Acting-User", user)
	}
	if body != nil {
		req.SetBody(body)
	}
	res, err := req.Execute(method, path)
	if err != nil {
		return fmt.Errorf("payssage: %s %s: %w", method, path, err)
	}

	if res.IsStatusFailure() {
		var apiErr APIError
		_ = json.Unmarshal(res.Bytes(), &apiErr)
		apiErr.StatusCode = res.StatusCode()
		if apiErr.Message == "" {
			apiErr.Message = apiErr.Title
		}
		return &apiErr
	}

	if out != nil {
		err = json.Unmarshal(res.Bytes(), out)
		if err != nil {
			return fmt.Errorf("payssage: decode: %w", err)
		}
	}

	return nil
}

type list[T any] struct {
	Items []T `json:"items"`
}

// APIError is returned when Payssage responds with a failure status.
// StatusCode is the HTTP status; the rest is the decoded RFC 9457 problem,
// which may be empty when the body was not a problem. Message is the
// problem's detail.
type APIError struct {
	StatusCode int    `json:"-"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Message    string `json:"detail"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("payssage: api error %d: %s", e.StatusCode, e.Message)
}

func IsNotFound(err error) bool {
	var apiErr *APIError
	if err == nil {
		return false
	}
	if e, ok := errors.AsType[*APIError](err); ok {
		return e.StatusCode == http.StatusNotFound || errors.Is(e, apiErr)
	}
	return false
}

func IsUnauthorized(err error) bool {
	if e, ok := errors.AsType[*APIError](err); ok {
		return e.StatusCode == http.StatusUnauthorized
	}
	return false
}

func IsConflict(err error) bool {
	if e, ok := errors.AsType[*APIError](err); ok {
		return e.StatusCode == http.StatusConflict
	}
	return false
}

func newPooledTransport() http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	t := base.Clone()
	t.MaxIdleConns = 128
	t.MaxIdleConnsPerHost = 64
	t.IdleConnTimeout = 90 * time.Second
	return t
}
