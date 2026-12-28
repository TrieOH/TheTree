// Package botcheck asks Cloudflare Turnstile whether a person sent a form.
package botcheck

import (
	"context"
	"log/slog"
	"time"

	"IdentityX/gen/errs"

	"github.com/TrieOH/ts/kit/telemetry"
	"resty.dev/v3"
)

const (
	verifyURL     = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	verifyTimeout = 5 * time.Second
)

// Turnstile verifies the tokens of one widget. A nil one lets everything
// through.
type Turnstile struct {
	secret string
	url    string
	client *resty.Client
}

// New is nil, no check at all, without a secret.
func New(secret string) *Turnstile {
	if secret == "" {
		return nil
	}
	return &Turnstile{secret: secret, url: verifyURL, client: resty.New().SetTimeout(verifyTimeout)}
}

// Check refuses a token that is missing, made up, used or expired. When
// Cloudflare can't say, it refuses too, with an error worth trying again: a
// check that lets everything through when it's down is one to take down.
func (t *Turnstile) Check(ctx context.Context, token *string) error {
	if t == nil {
		return nil
	}
	if token == nil || *token == "" {
		return errs.ErrBotCheckFailed
	}
	var answer struct {
		Success bool     `json:"success"`
		Codes   []string `json:"error-codes"`
	}
	resp, err := t.client.R().SetContext(ctx).
		SetFormData(map[string]string{"secret": t.secret, "response": *token}).
		SetResult(&answer).SetResultError(&answer).
		Post(t.url)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not reach the bot check", telemetry.Err(err))
		return errs.ErrBotCheckUnavailable
	}
	if answer.Success && resp.IsStatusSuccess() {
		return nil
	}
	for _, code := range answer.Codes {
		if code == "missing-input-response" || code == "invalid-input-response" || code == "timeout-or-duplicate" {
			return errs.ErrBotCheckFailed
		}
	}
	// A wrong secret, or Cloudflare failing: nobody could send a report.
	telemetry.Log().ErrorContext(ctx, "the bot check can't verify tokens",
		slog.Int("status", resp.StatusCode()), slog.Any("codes", answer.Codes))
	return errs.ErrBotCheckUnavailable
}
