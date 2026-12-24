package mercado_pago_provider

import (
	"context"
	"time"

	"resty.dev/v3"
)

// mpWriteAttempts and mpRetryBackoff bound the retries of a MercadoPago
// write. Variables so tests can shorten the wait.
var (
	mpWriteAttempts = 3
	mpRetryBackoff  = 300 * time.Millisecond
)

// postIdempotent POSTs a write to MercadoPago under a fixed X-Idempotency-Key
// and retries it when the outcome is unknown: a transport error or timeout
// (MercadoPago may have applied the write) or a 5xx. MercadoPago answers a
// repeated key with the original result instead of applying the write again,
// so a retry never creates a second payment or refund. A 4xx is final and is
// returned as is. The caller's context ending stops the retries.
//
// The key must identify the write, not the attempt: the same intent always
// sends the same key.
func (p *Provider) postIdempotent(ctx context.Context, accessToken, key, url string, headers map[string]string, body, result, resultErr any) (*resty.Response, error) {
	for attempt := 1; ; attempt++ {
		resp, err := p.httpClient.R().
			SetContext(ctx).
			SetHeader("Authorization", "Bearer "+accessToken).
			SetHeader("X-Idempotency-Key", key).
			SetHeaders(headers).
			SetBody(body).
			SetResult(result).
			SetResultError(resultErr).
			Post(url)

		retryable := (err != nil && ctx.Err() == nil) || (err == nil && resp.StatusCode() >= 500)
		if !retryable || attempt == mpWriteAttempts {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return resp, err
		case <-time.After(mpRetryBackoff * time.Duration(attempt)):
		}
	}
}

// checkoutIdempotencyKey is the key of an intent's payment: one payment per
// intent. A new attempt after a failure is a new checkout, so a new intent
// and a new key.
func checkoutIdempotencyKey(intentID string) string { return intentID }

// refundIdempotencyKey is the key of an intent's refund: refunds are full,
// so there is at most one per intent.
func refundIdempotencyKey(intentID string) string { return intentID + "-refund" }
