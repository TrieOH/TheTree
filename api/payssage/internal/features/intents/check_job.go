package intents

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"payssage/errs"
	"payssage/internal/alerts"
	"payssage/internal/events"
	"payssage/internal/sqlc"
	"payssage/models"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// CheckArgs looks at a payment again: an open one until it's settled, at the
// latest at its deadline, and a finished one once, to make sure the app was
// told and our cut was paid.
type CheckArgs struct {
	IntentID uuid.UUID `json:"intent_id"`
}

func (CheckArgs) Kind() string { return "payment.check" }

// SweepJob queues the checks that got lost, of payments and refunds,
// and deletes old card attempts. It runs beside webhook.redrive.
const SweepJob = "payment.sweep"

const (
	// settledCheck is when a finished payment is looked at. The provider's
	// webhook normally arrives first, and makes it a no-op.
	settledCheck = time.Minute
	// An open payment is checked after an hour, and then less and less often.
	firstCheck = time.Hour
	// stuckAfter is when Payssage stops asking about an open payment.
	stuckAfter = 30 * 24 * time.Hour

	sweepAfter = 5 * time.Minute
	sweepBatch = 100
)

// Check recovers from webhooks that never arrived. At the deadline it cancels
// what's still open. When it was paid after all, that's what the app hears:
// Payssage never refunds by itself.
func (o *Operations) Check(ctx context.Context, args CheckArgs) error {
	intent, err := o.DB.GetIntentByID(ctx, args.IntentID)
	if err != nil {
		return err
	}
	if !intent.Status.Open() {
		return o.checkSettled(ctx, intent)
	}
	expired := intent.Expired(time.Now())

	provider, err := o.provider(ctx, intent)
	if err != nil {
		return err
	}
	err = provider.Refresh(ctx, intent)
	if errors.Is(err, errs.ErrNoPaymentAtProvider) {
		err = nil
		if expired {
			intent.Status = models.IntentStatusCancelled
		}
	} else if err == nil && expired && intent.Status.Open() {
		err = provider.CancelPendingPayment(ctx, intent)
	}
	if unreachable(err) {
		// Nothing can be read or cancelled without the seller's token.
		o.Events.SellerLost(ctx, intent.WalletID, intent.SellerID, intent.Sandbox, slog.String("intent_id", intent.ID.String()), telemetry.Err(err))
		return o.DB.UnfollowIntent(ctx, intent.ID)
	}
	var perr *errs.ProviderError
	if errors.As(err, &perr) && perr.Status == http.StatusUnauthorized {
		// The token died, but the seller can connect again.
		o.Events.SellerLost(ctx, intent.WalletID, intent.SellerID, intent.Sandbox, slog.String("intent_id", intent.ID.String()), telemetry.Err(err))
		o.checkLater(ctx, intent, time.Now().Add(firstCheck))
		return nil
	}
	if err != nil {
		return err // tried again, so a payment made in between is read then
	}

	updated, err := o.Settle(ctx, intent, nil)
	if err != nil {
		return err
	}
	if !updated.Status.Open() {
		return o.checkSettled(ctx, updated)
	}
	if time.Since(updated.CreatedAt) > stuckAfter {
		alerts.Raise(ctx, alerts.PaymentStuck, slog.String("intent_id", updated.ID.String()))
		return o.DB.SetIntentCheckAt(ctx, sqlc.SetIntentCheckAtParams{ID: updated.ID, CheckAt: nil})
	}
	o.checkLater(ctx, updated, nextCheck(updated))
	return nil
}

// checkSettled ends the checks of a finished payment. The app is told, if no
// webhook did it before.
func (o *Operations) checkSettled(ctx context.Context, intent *models.Intent) error {
	// A failed one never reached the provider, and the checkout's answer
	// already said so.
	if intent.Status != models.IntentStatusFailed {
		err := o.Events.Emit(ctx, func(context.Context) (models.WebhookEvent, error) { return events.Payment(intent, nil), nil })
		if err != nil {
			return err
		}
	}
	if intent.CutMissing() {
		// The provider can take a moment to list our cut, so read it again.
		provider, err := o.provider(ctx, intent)
		if err != nil {
			return err
		}
		err = provider.Refresh(ctx, intent)
		if err != nil && !unreachable(err) {
			return err
		}
		intent, err = o.Settle(ctx, intent, nil)
		if err != nil {
			return err
		}
		if intent.CutMissing() {
			alerts.Raise(ctx, alerts.CutMissing, slog.String("intent_id", intent.ID.String()), slog.Int64("fee_cents", intent.FeeCents))
		}
	}
	return o.DB.SetIntentCheckAt(ctx, sqlc.SetIntentCheckAtParams{ID: intent.ID, CheckAt: nil})
}

// Sweep queues the checks that are overdue: their job was lost, or gave up.
func (o *Operations) Sweep(ctx context.Context) error {
	overdue, err := o.DB.ListOverdueIntents(ctx, sqlc.ListOverdueIntentsParams{Before: time.Now().Add(-sweepAfter), MaxRows: sweepBatch})
	if err != nil {
		return err
	}
	for _, id := range overdue {
		err = errors.Join(err, o.Jobs.Enqueue(ctx, CheckArgs{IntentID: id}))
	}
	return errors.Join(err, o.sweepRefunds(ctx), o.DB.DeleteOldCardAttempts(ctx))
}

// nextCheck waits as long as the payment is old, so one that takes days isn't
// asked about every hour.
func nextCheck(intent *models.Intent) time.Time {
	next := time.Now().Add(min(max(time.Since(intent.CreatedAt), firstCheck), libjobs.MaxDelay))
	if intent.ExpiresAt != nil && intent.ExpiresAt.Before(next) {
		return *intent.ExpiresAt
	}
	return next
}

// checkLater saves when a payment is looked at next, and queues it. A failure
// is logged, not returned: the payment itself went through, and the sweep
// finds the check.
func (o *Operations) checkLater(ctx context.Context, intent *models.Intent, at time.Time) {
	ctx = context.WithoutCancel(ctx)
	err := o.DB.SetIntentCheckAt(ctx, sqlc.SetIntentCheckAtParams{ID: intent.ID, CheckAt: &at})
	if err == nil {
		err = o.Jobs.EnqueueAfter(ctx, CheckArgs{IntentID: intent.ID}, max(time.Until(at), 0))
	}
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "payment check not queued",
			slog.String("intent_id", intent.ID.String()), telemetry.Err(err))
	}
}

// unknownOutcome reports whether a failed call may have been done anyway: no
// answer, an error of the provider's own, or a 429, which two real refunds
// answered while going through.
func unknownOutcome(err error) bool {
	var perr *errs.ProviderError
	return errors.Is(err, errs.ErrProviderRequestFailed) || errors.Is(err, errs.ErrRefundNotDone) ||
		(errors.As(err, &perr) && (perr.Status >= http.StatusInternalServerError || perr.Status == http.StatusTooManyRequests))
}

// unreachable reports whether err means the seller's payments can't be
// followed any more.
func unreachable(err error) bool {
	var revoked *errs.SellerRevokedError
	var reconnect *errs.SellerReconnectRequiredError
	var noToken *errs.WebhookSellerTokenMissingError
	return errors.As(err, &revoked) || errors.As(err, &reconnect) || errors.As(err, &noToken)
}

// afterFailure reads a payment at the provider before a failed call is
// reported. It returns nil when the payment turns out to be what wanted says,
// and otherwise the call's own error, with whatever was read already saved.
func (o *Operations) afterFailure(ctx context.Context, intent *models.Intent, cause error, wanted func(*models.Intent) bool) error {
	if unknownOutcome(cause) {
		alerts.Raise(ctx, alerts.ProviderDown, slog.String("provider", intent.Provider), telemetry.Err(cause))
	}
	provider, err := o.provider(ctx, intent)
	if err != nil {
		return err
	}
	if provider.Refresh(ctx, intent) != nil {
		return cause
	}
	updated, err := o.Settle(ctx, intent, nil)
	if err != nil {
		return cause
	}
	*intent = *updated
	if wanted(intent) {
		return nil
	}
	return cause
}
