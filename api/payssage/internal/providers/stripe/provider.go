// Package stripe is Stripe, for a platform whose sellers have full Stripe
// accounts and are charged directly. Stripe then handles their documents and
// covers losses, and our cut is an application fee.
package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/internal/providers"
	"payssage/models"

	"github.com/TrieOH/ts/kit/telemetry"
	"resty.dev/v3"
)

const Name = "stripe"

// apiVersion is the one the lab recorded. A platform's own default could
// answer in another shape.
const apiVersion = "2024-06-20"

var _ providers.Provider = (*Provider)(nil)

// Settings are Stripe's addresses, and ours for a browser to come back to.
type Settings struct {
	APIURL     string
	ConnectURL string
	ReturnURL  string
	// AnyKey takes keys that don't say which mode they are for: test mode's.
	AnyKey bool
}

// Provider is one platform on Stripe. It only sees the sellers and payments
// of that platform.
type Provider struct {
	Settings

	app        models.ProviderApp
	db         *db.DB
	httpClient *resty.Client
}

func NewProvider(settings Settings, app models.ProviderApp, queries *db.DB, httpClient *resty.Client) *Provider {
	return &Provider{Settings: settings, app: app, db: queries, httpClient: httpClient}
}

const (
	attempts     = 3
	retryBackoff = 300 * time.Millisecond
)

// request is one call. Account is the seller it's made on, empty for the
// platform's own. Key makes it safe to send twice.
type request struct {
	method, url, account, key string
	params                    url.Values
}

// call sends a request, again when nobody knows if it worked and it has a
// key. Stripe answers the same key with the first answer.
func (p *Provider) call(ctx context.Context, req request, out any) error {
	for attempt := 1; ; attempt++ {
		r := p.httpClient.R().SetContext(ctx).SetHeader("Authorization", "Bearer "+p.app.ClientSecret).SetHeader("Stripe-Version", apiVersion)
		if req.account != "" {
			r.SetHeader("Stripe-Account", req.account)
		}
		if req.key != "" {
			r.SetHeader("Idempotency-Key", req.key)
		}
		if req.method == http.MethodGet {
			r.SetQueryParamsFromValues(req.params)
		} else {
			r.SetFormDataFromValues(req.params)
		}
		resp, err := r.Execute(req.method, req.url)
		if err == nil && resp.StatusCode() < http.StatusInternalServerError {
			return p.read(ctx, resp, out)
		}
		if req.key == "" || attempt == attempts || ctx.Err() != nil {
			if err != nil {
				return fmt.Errorf("%w: stripe %s: %w", errs.ErrProviderRequestFailed, req.method, err)
			}
			return p.read(ctx, resp, out)
		}
		select {
		case <-ctx.Done():
		case <-time.After(retryBackoff * time.Duration(attempt)):
		}
	}
}

// refusedError is a card Stripe refused, with the payment it was for.
type refusedError struct{ payment paymentIntent }

func (*refusedError) Error() string { return "stripe refused the card" }

func (p *Provider) read(ctx context.Context, resp *resty.Response, out any) error {
	if !resp.IsStatusFailure() {
		return json.Unmarshal(resp.Bytes(), out)
	}
	var body struct {
		Error struct {
			Code          string         `json:"code"`
			Message       string         `json:"message"`
			PaymentIntent *paymentIntent `json:"payment_intent"`
		} `json:"error"`
	}
	_ = json.Unmarshal(resp.Bytes(), &body)
	if resp.StatusCode() == http.StatusPaymentRequired && body.Error.PaymentIntent != nil {
		return &refusedError{payment: *body.Error.PaymentIntent}
	}
	// Only the code and the message: the rest has the buyer in it.
	telemetry.Log().WarnContext(ctx, "stripe call failed",
		slog.Int("status", resp.StatusCode()), slog.String("code", body.Error.Code), slog.String("message", body.Error.Message))
	return &models.ProviderError{
		Provider: Name, Status: resp.StatusCode(), Message: body.Error.Message, Code: body.Error.Code, Reason: reasons[body.Error.Code],
	}
}

// reasons are the errors an app can do something about.
var reasons = map[string]string{
	"balance_insufficient": "the seller doesn't have enough balance at Stripe for this refund",
	"account_invalid":      "the seller disconnected at Stripe, and has to connect again",
	"resource_missing":     "the card token doesn't exist on this seller's account, or was already used",
}

// CheckApp asks Stripe who the key belongs to. A key for the other mode is
// refused: a sandbox wallet must never charge for real, nor a real one hand
// things out for test money.
func (p *Provider) CheckApp(ctx context.Context) error {
	if !p.AnyKey && strings.Contains(p.app.ClientSecret, "_test_") != p.app.Sandbox {
		return errs.ErrCollectorKeyMode
	}
	err := p.call(ctx, request{method: http.MethodGet, url: p.APIURL + "/v1/account"}, &struct{}{})
	var perr *models.ProviderError
	if errors.As(err, &perr) && perr.Status == http.StatusUnauthorized {
		return errs.ErrCollectorCredentials
	}
	return err
}

// Capabilities are what Stripe can do in Brazil.
func (*Provider) Capabilities() models.ProviderCapabilities {
	return models.ProviderCapabilities{
		Provider: Name, Methods: []models.PaymentMethod{models.PaymentMethodPix, models.PaymentMethodCard},
		PartialRefunds: true, CanKeepCutOnRefund: true, SellerSignsUp: true,
	}
}

// seller is the one a payment goes to, as this app sees them.
func (p *Provider) seller(ctx context.Context, id uuid.UUID) (*models.Seller, error) {
	return p.db.GetSeller(ctx, db.GetSellerParams{ID: id, Sandbox: p.app.Sandbox, CollectorID: p.app.CollectorID})
}
