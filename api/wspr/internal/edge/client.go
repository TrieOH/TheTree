// Package edge talks to the optional Cloudflare Worker + D1 edge store.
// When BaseURL is empty, all calls are no-ops (solo/VPS mode).
package edge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
	"uuid"
	"wspr/errs"
)

type FenceItem struct {
	LookupHash    string `json:"lookup_hash"`
	FencedVersion int64  `json:"fenced_version"`
	Revoked       bool   `json:"revoked"`
}

type PushItem struct {
	LookupHash string    `json:"lookup_hash"`
	KeyID      uuid.UUID `json:"key_id"`
	Version    int64     `json:"version"`
	Nonce      string    `json:"nonce"`
	Ciphertext string    `json:"ciphertext"`
}

type Client interface {
	Enabled() bool
	Fence(ctx context.Context, items []FenceItem) error
	Push(ctx context.Context, items []PushItem) error
}

type HTTPClient struct {
	BaseURL string
	Secret  string
	HTTP    *http.Client
}

func New(baseURL, secret string) *HTTPClient {
	return &HTTPClient{
		BaseURL: baseURL,
		Secret:  secret,
		HTTP:    &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *HTTPClient) Enabled() bool {
	return c != nil && c.BaseURL != ""
}

func (c *HTTPClient) Fence(ctx context.Context, items []FenceItem) error {
	if !c.Enabled() || len(items) == 0 {
		return nil
	}
	return c.post(ctx, "/_edge/fence", map[string]any{"items": items})
}

func (c *HTTPClient) Push(ctx context.Context, items []PushItem) error {
	if !c.Enabled() || len(items) == 0 {
		return nil
	}
	return c.post(ctx, "/_edge/push", map[string]any{"items": items})
}

func (c *HTTPClient) post(ctx context.Context, path string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Secret != "" {
		req.Header.Set("X-Edge-Secret", c.Secret)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", errs.ErrEdgeUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%w: status %d: %s", errs.ErrEdgeUnavailable, resp.StatusCode, string(msg))
	}
	return nil
}
