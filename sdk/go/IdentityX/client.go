package idx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"resty.dev/v3"
)

// DefaultIssuer is the iss IdentityX's hosted instance signs with.
const DefaultIssuer = "https://identityx.com.br"

type Config struct {
	BaseURL   string
	APIKey    string
	ProjectID uuid.UUID
	// Issuer is the iss tokens must carry: the IdentityX instance's ISSUER.
	// Empty means DefaultIssuer.
	Issuer string
	// Domain, when set, pins the project's verified domain: tokens must
	// carry it in subject.domain. Leave it empty to accept tokens with any
	// domain or none.
	Domain string
	Debug  bool
}

type Client struct {
	// http sends the Backend's own API key.
	http *resty.Client
	// asCaller sends no credential of its own, for requests made with someone
	// else's. IdentityX reads an API key before a token, so with ours along it
	// would answer for the Backend instead.
	asCaller *resty.Client

	projectID uuid.UUID
	issuer    string
	domain    string

	Tokens   *TokenService
	Actors   *ActorService
	Profiles *ProfileService
}

func NewClient(cfg Config) (*Client, error) {
	if cfg.ProjectID == uuid.Nil() {
		return nil, &ConfigError{Field: "ProjectID", Message: "required"}
	}
	if cfg.APIKey == "" {
		return nil, &ConfigError{Field: "APIKey", Message: "required"}
	}

	if cfg.BaseURL == "" {
		return nil, &ConfigError{Field: "BaseURL", Message: "required"}
	}

	// Clone DefaultTransport with a larger per-host idle pool: Go's default
	// MaxIdleConnsPerHost is 2, which discards idle keep-alive sockets under
	// concurrent bursts to IdentityX. otelhttp.NewTransport injects traceparent
	// from the request context so calls join the caller's distributed trace.
	transport := otelhttp.NewTransport(newPooledTransport())
	newHTTP := func() *resty.Client {
		return resty.NewWithClient(&http.Client{Transport: transport}).
			SetBaseURL(strings.TrimRight(cfg.BaseURL, "/")).
			SetTimeout(30*time.Second).
			SetHeader("Accept", "application/json").
			SetDebug(cfg.Debug)
	}

	issuer := cfg.Issuer
	if issuer == "" {
		issuer = DefaultIssuer
	}

	c := &Client{
		http:      newHTTP().SetHeader("X-API-Key", cfg.APIKey),
		asCaller:  newHTTP(),
		projectID: cfg.ProjectID,
		issuer:    issuer,
		domain:    cfg.Domain,
	}

	c.Tokens = &TokenService{client: c, cacheTTL: time.Hour, unknownKeyCooldown: 30 * time.Second}
	c.Actors = &ActorService{client: c}
	c.Profiles = &ProfileService{client: c}
	return c, nil
}

func (c *Client) Close() error {
	return errors.Join(c.http.Close(), c.asCaller.Close())
}

// send executes req and decodes a 2xx body into the request's result. Any
// 4xx/5xx comes back as *APIError carrying the HTTP status, whatever the body
// looks like.
func (c *Client) send(req *resty.Request, method, path string) error {
	res, err := req.SetResponseExpectContentType("application/json").Execute(method, path)
	if err != nil {
		return fmt.Errorf("idx: %s %s: %w", method, path, err)
	}
	if res.IsStatusFailure() {
		apiErr := &APIError{}
		_ = json.Unmarshal(res.Bytes(), apiErr)
		_ = json.Unmarshal(res.Bytes(), &apiErr.members)
		apiErr.StatusCode = res.StatusCode()
		if apiErr.Message == "" {
			apiErr.Message = apiErr.Title
		}
		if apiErr.Message == "" {
			apiErr.Message = res.String()
		}
		return apiErr
	}
	return nil
}

// Bootstrap creates a client and fetches the initial JWKS (5s timeout) so the
// caller can verify tokens immediately.
func Bootstrap(ctx context.Context, cfg Config) (*Client, error) {
	client, err := NewClient(cfg)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err = client.Tokens.GetJWKS(ctx, false)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// MustBootstrap is Bootstrap that panics on failure — for boot-time callers
// that treat an unreachable IdentityX as fatal.
func MustBootstrap(ctx context.Context, cfg Config) *Client {
	client, err := Bootstrap(ctx, cfg)
	if err != nil {
		panic(err)
	}
	return client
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
