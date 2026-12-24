package intents

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"payssage/errs"
	"payssage/models"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// CheckArgs looks at an open payment again, at the latest at its deadline.
type CheckArgs struct {
	IntentID uuid.UUID `json:"intent_id"`
}

func (CheckArgs) Kind() string { return "payment.check" }

// Check cancels a payment whose deadline has passed. When it was paid after
// all, that's what the app hears: Payssage never refunds by itself.
func (o *Operations) Check(ctx context.Context, args CheckArgs) error {
	intent, err := o.Intents.GetByID(ctx, args.IntentID)
	if err != nil {
		return err
	}
	if !intent.Status.Open() || intent.ExpiresAt == nil {
		return nil
	}
	if !intent.Expired(time.Now()) {
		o.checkLater(ctx, intent)
		return nil
	}

	provider, err := o.provider(ctx, intent)
	if err != nil {
		return err
	}
	err = provider.Refresh(ctx, intent)
	if errors.Is(err, errs.ErrNoPaymentAtProvider) {
		intent.Status = models.IntentStatusCancelled
		err = nil
	}
	if err == nil && intent.Status.Open() {
		err = provider.CancelPendingPayment(ctx, intent)
	}
	if err != nil {
		return err // tried again, so a payment made in between is read then
	}
	updated, err := o.Intents.Update(ctx, *intent)
	if err != nil {
		return err
	}
	return o.Events.Payment(ctx, updated, nil)
}

// checkLater queues the next look at an open payment. One that couldn't be
// queued is logged, not returned: the payment itself went through.
func (o *Operations) checkLater(ctx context.Context, intent *models.Intent) {
	if intent.CheckAt == nil {
		return
	}
	delay := min(time.Until(*intent.CheckAt), libjobs.MaxDelay)
	err := o.Jobs.EnqueueAfter(ctx, CheckArgs{IntentID: intent.ID}, max(delay, 0))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "payment check not queued",
			slog.String("intent_id", intent.ID.String()), telemetry.Err(err))
	}
}

// pixDeadline is how long a Pix waits when neither the app nor the wallet
// says.
const pixDeadline = 30 * time.Minute

// deadline is when a new payment expires: what the app asked for, else the
// wallet's default. A card without either has none.
func deadline(wallet *models.Wallet, payload models.CreateIntentInput) (*time.Time, error) {
	now := time.Now()
	if payload.ExpiresAt != nil {
		if !payload.ExpiresAt.After(now) {
			return nil, errs.ErrDeadlineInThePast
		}
		return payload.ExpiresAt, nil
	}
	if wallet.DefaultDeadlineMinutes != nil {
		return new(now.Add(time.Duration(*wallet.DefaultDeadlineMinutes) * time.Minute)), nil
	}
	var data struct {
		Method string `json:"payment_method_id"`
	}
	_ = json.Unmarshal(payload.CheckoutData, &data)
	if data.Method == "pix" {
		return new(now.Add(pixDeadline)), nil
	}
	return nil, nil //nolint:nilnil // no deadline is an answer
}
