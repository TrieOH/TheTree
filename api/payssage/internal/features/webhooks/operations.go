package webhooks

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"payssage/gen/errs"
	"payssage/internal/providers"
	"payssage/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	Payments Settler
	Sellers  SellerKeeper
	Apps     *providers.Apps
}

// Settler saves what a provider said about a payment (intents.Operations).
type Settler interface {
	Settle(ctx context.Context, intent *models.Intent, payload []byte) (*models.Intent, error)
}

// SellerKeeper is told when a seller changes at the provider (oauth.Operations).
type SellerKeeper interface {
	AccountGone(ctx context.Context, app models.ProviderApp, providerUserID string) error
	AccountChanged(ctx context.Context, app models.ProviderApp, account *models.ProviderAccount) error
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Receive(ctx context.Context, payload models.ReceiveWebhookInput) error {
	app, err := o.Apps.ByKey(ctx, payload.App)
	if errors.Is(err, database.ErrNotFound) || (err == nil && payload.App.CollectorID == nil && app.Provider != payload.Provider) {
		return errs.ErrUnknownWebhookProvider
	}
	if err != nil {
		return err
	}
	handler, err := o.Apps.Provider(app)
	if err != nil {
		return err
	}

	err = handler.VerifySignature(ctx, payload.Request, payload.RawBody)
	if err != nil {
		return err
	}

	news, err := handler.Parse(ctx, payload.Request, payload.RawBody)
	if err != nil {
		if ignorable(err) {
			telemetry.Log().InfoContext(ctx, "webhook acknowledged, not processed",
				slog.String("provider", app.Provider),
				telemetry.Err(err),
			)
			return nil
		}
		return err
	}
	if news.AccountGone != "" {
		return o.Sellers.AccountGone(ctx, app, news.AccountGone)
	}
	if news.Account != nil {
		return o.Sellers.AccountChanged(ctx, app, news.Account)
	}
	if news.Payload == nil {
		news.Payload = payload.RawBody
	}
	_, err = o.Payments.Settle(ctx, news.Payment, news.Payload)
	return err
}

// ignorable reports whether a webhook Parse failure is one to acknowledge
// and drop rather than fail (which makes the provider retry).
func ignorable(err error) bool {
	if errors.Is(err, database.ErrNotFound) {
		return true
	}
	var unhandled *errs.UnhandledWebhookEventError
	var noIntent *errs.WebhookIntentNotFoundError
	var gone *errs.WebhookSellerTokenMissingError // the seller left: nobody can read it
	var perr *models.ProviderError
	return errors.As(err, &unhandled) ||
		errors.As(err, &noIntent) ||
		errors.As(err, &gone) ||
		(errors.As(err, &perr) && perr.Status == http.StatusNotFound)
}
