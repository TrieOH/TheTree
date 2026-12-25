package intents

import (
	"context"
	"errors"
	"log/slog"
	"payssage/errs"
	"payssage/internal/alerts"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/events"
	"payssage/internal/sqlc"
	"payssage/models"
	"slices"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
)

// CreateRefund gives back some items, an amount, or everything left.
func (o *Operations) CreateRefund(ctx context.Context, intentID uuid.UUID, req models.RefundRequest) (*models.Refund, error) {
	intent, err := o.DB.GetIntentByID(ctx, intentID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Refunds(ctx, intent.WalletID)
	if err != nil {
		return nil, err
	}
	return o.requestRefund(ctx, intent, req)
}

func (o *Operations) ListRefunds(ctx context.Context, intentID uuid.UUID) ([]models.Refund, error) {
	intent, err := o.GetIntent(ctx, intentID)
	if err != nil {
		return nil, err
	}
	return o.refunds(ctx, intent.ID)
}

// refunds are a payment's, with the items they gave back.
func (o *Operations) refunds(ctx context.Context, intentID uuid.UUID) ([]models.Refund, error) {
	refunds, err := o.DB.ListRefunds(ctx, intentID)
	if err != nil {
		return nil, err
	}
	items, err := o.DB.ListRefundItems(ctx, intentID)
	if err != nil {
		return nil, err
	}
	for i := range refunds {
		for _, item := range items {
			if item.RefundID == refunds[i].ID {
				refunds[i].Items = append(refunds[i].Items, models.RefundItem{ItemID: item.ItemID, Quantity: item.Quantity})
			}
		}
	}
	return refunds, nil
}

// saveRefund saves a refund and its items. It needs a transaction.
func (o *Operations) saveRefund(ctx context.Context, refund models.Refund) (*models.Refund, error) {
	saved, err := o.DB.CreateRefund(ctx, sqlc.CreateRefundParams{
		IntentID: refund.IntentID, AmountCents: refund.AmountCents, FeeCents: refund.FeeCents, Status: refund.Status,
		Reason: refund.Reason, RequestedByKind: refund.RequestedByKind, RequestedByID: refund.RequestedByID,
		IdempotencyKey: refund.IdempotencyKey, ProviderRefundID: refund.ProviderRefundID,
	})
	if err != nil || len(refund.Items) == 0 {
		return saved, err
	}
	saved.Items = refund.Items
	for _, item := range refund.Items {
		err = o.DB.CreateRefundItem(ctx, sqlc.CreateRefundItemParams{RefundID: saved.ID, ItemID: item.ItemID, Quantity: item.Quantity})
		if err != nil {
			return nil, err
		}
	}
	return saved, nil
}

func (o *Operations) requestRefund(ctx context.Context, intent *models.Intent, req models.RefundRequest) (*models.Refund, error) {
	refund, err := o.openRefund(ctx, intent, req)
	if err != nil {
		return nil, err
	}
	if refund.Status != models.RefundStatusPending {
		return refund, nil // the same request again
	}
	sent, err := o.sendRefund(ctx, intent, refund)
	if sent != nil && sent.Status == models.RefundStatusPending {
		return sent, nil // the app hears how it ends
	}
	return sent, err
}

// openRefund saves a refund before anything is asked of the provider. The
// payment is locked, so refunds asked for at the same time can't give back
// more than was paid.
func (o *Operations) openRefund(ctx context.Context, intent *models.Intent, req models.RefundRequest) (*models.Refund, error) {
	var refund *models.Refund
	err := o.DB.WithTx(ctx, func(ctx context.Context) error {
		locked, err := o.DB.LockIntent(ctx, intent.ID)
		if err != nil {
			return err
		}
		earlier, err := o.refunds(ctx, intent.ID)
		if err != nil {
			return err
		}
		left := locked.AmountCents
		pending := false
		for i, r := range earlier {
			if r.IdempotencyKey != nil && *r.IdempotencyKey == req.IdempotencyKey {
				if req.AmountCents != nil && *req.AmountCents != r.AmountCents {
					return errs.ErrRefundKeyReused
				}
				refund = &earlier[i]
				return nil
			}
			if r.Status != models.RefundStatusFailed {
				left -= r.AmountCents
			}
			if r.Status == models.RefundStatusPending {
				pending = true
			}
		}
		switch {
		case pending:
			return errs.ErrRefundInProgress
		case locked.Status != models.IntentStatusSucceeded:
			return &errs.IntentStatusError{Action: "refunded", IntentStatus: string(locked.Status)}
		}
		wanted, err := o.refundOf(ctx, locked, req, left)
		if err != nil {
			return err
		}
		refund, err = o.saveRefund(ctx, *wanted)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, refunded(intent, refund))
	})
	return refund, err
}

func refunded(intent *models.Intent, refund *models.Refund) audit.Event {
	return audit.Event{
		Action: models.AuditPaymentRefunded, WalletID: &intent.WalletID, Target: &intent.ID,
		After: audit.Fields{"refund_id": refund.ID, "amount_cents": refund.AmountCents},
	}
}

// refundOf works out what a request gives back, and that there is that much
// left.
func (o *Operations) refundOf(ctx context.Context, intent *models.Intent, req models.RefundRequest, left int64) (*models.Refund, error) {
	kind, id := authz.Caller(ctx)
	refund := &models.Refund{
		IntentID: intent.ID, AmountCents: left, Status: models.RefundStatusPending, RequestedByKind: kind, RequestedByID: id,
	}
	if req.IdempotencyKey != "" {
		refund.IdempotencyKey = &req.IdempotencyKey
	}
	if req.Reason != nil {
		refund.Reason = *req.Reason
	}
	switch {
	case req.Items != nil && req.AmountCents != nil:
		return nil, errs.ErrRefundItemsOrAmount
	case req.AmountCents != nil:
		refund.AmountCents = *req.AmountCents
	case req.Items != nil:
		items, err := o.DB.ListIntentItems(ctx, intent.ID)
		if err != nil {
			return nil, err
		}
		refund.AmountCents = 0
		for _, wanted := range *req.Items {
			i := slices.IndexFunc(items, func(item models.Item) bool { return item.ID == wanted.ItemID })
			if i < 0 || wanted.Quantity > items[i].Quantity-items[i].RefundedQuantity {
				return nil, &errs.RefundItemError{ItemID: wanted.ItemID}
			}
			items[i].RefundedQuantity += wanted.Quantity // the same item twice in one request
			refund.AmountCents += int64(wanted.Quantity) * items[i].UnitPriceCents
			refund.Items = append(refund.Items, wanted)
		}
	}
	if refund.AmountCents <= 0 || refund.AmountCents > left {
		return nil, &errs.RefundTooMuchError{LeftCents: int(left)}
	}
	return refund, nil
}

// sendRefund asks the provider for a saved refund, and settles it. The refund's
// ID is the provider's idempotency key, so asking again never pays twice. It
// returns the provider's error with the refund still pending when nobody knows
// if it happened: refund.check asks again.
func (o *Operations) sendRefund(ctx context.Context, intent *models.Intent, refund *models.Refund) (*models.Refund, error) {
	provider, err := o.provider(ctx, intent)
	if err != nil {
		return nil, err
	}
	confirmed, cause := provider.Refund(ctx, intent, refund)
	if cause == nil {
		refund, err = o.confirmRefund(ctx, intent, refund, *confirmed)
		if err != nil {
			return nil, err
		}
	}
	// Read the payment in any case: an error can be a refund that happened,
	// and only the payment tells how much of our cut went back.
	unread := provider.Refresh(ctx, intent)
	if unread == nil {
		_, unread = o.Settle(ctx, intent, nil)
	}
	if unread != nil {
		telemetry.Log().WarnContext(ctx, "payment not read after its refund", slog.String("refund_id", refund.ID.String()), telemetry.Err(unread))
	}
	refund, err = o.DB.GetRefund(ctx, refund.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case refund.Status == models.RefundStatusSucceeded:
		return refund, nil
	case unknownOutcome(cause):
		if !errors.Is(cause, errs.ErrRefundNotDone) {
			alerts.Raise(ctx, alerts.ProviderDown, slog.String("provider", intent.Provider), telemetry.Err(cause))
		}
		enqueued := o.Jobs.EnqueueAfter(ctx, CheckRefundArgs{RefundID: refund.ID}, settledCheck)
		if enqueued != nil {
			telemetry.Log().ErrorContext(ctx, "refund check not queued", slog.String("refund_id", refund.ID.String()), telemetry.Err(enqueued))
		}
		return refund, cause
	}
	o.Audit.FailedIf(ctx, cause, refunded(intent, refund))
	telemetry.Log().ErrorContext(ctx, "refund failed", slog.String("refund_id", refund.ID.String()), telemetry.Err(cause))
	err = o.Events.Emit(ctx, func(ctx context.Context) (models.WebhookEvent, error) {
		refund, err = o.DB.FailRefund(ctx, sqlc.FailRefundParams{ID: refund.ID, Failure: failureText(cause)})
		if err != nil {
			return models.WebhookEvent{}, err
		}
		return events.Refund(intent, refund), nil
	})
	if err != nil {
		return nil, err
	}
	return refund, cause
}

// failureText is why a refund failed, in words an app can show the organizer.
func failureText(cause error) string {
	var perr *errs.ProviderError
	if errors.As(cause, &perr) && perr.Reason != "" {
		return perr.Reason
	}
	return cause.Error()
}

func (o *Operations) confirmRefund(ctx context.Context, intent *models.Intent, refund *models.Refund, confirmed models.ProviderRefund) (*models.Refund, error) {
	var done *models.Refund
	err := o.Events.Emit(ctx, func(ctx context.Context) (models.WebhookEvent, error) {
		_, err := o.DB.LockIntent(ctx, intent.ID)
		if err == nil {
			done, err = o.DB.SucceedRefund(ctx, sqlc.SucceedRefundParams{ID: refund.ID, ProviderRefundID: &confirmed.ID, FeeCents: confirmed.FeeCents})
		}
		if err == nil {
			_, err = o.DB.SumIntentRefunds(ctx, intent.ID)
		}
		if err != nil {
			return models.WebhookEvent{}, err
		}
		return events.Refund(intent, done), nil
	})
	return done, err
}

// Settle saves what the provider said about a payment, with its refunds and
// disputes, and tells the app what's new. Everything that reads a payment ends
// here, so it doesn't matter who learns first.
func (o *Operations) Settle(ctx context.Context, intent *models.Intent, payload []byte) (*models.Intent, error) {
	var outbox events.Outbox
	updated, err := o.DB.InTx(ctx, func(ctx context.Context) (*models.Intent, error) {
		_, err := o.save(ctx, intent) // locks the payment
		if err != nil {
			return nil, err
		}
		err = o.recordRefunds(ctx, intent, &outbox)
		if err != nil {
			return nil, events.Internal("record refunds", err)
		}
		err = o.recordDispute(ctx, intent, &outbox)
		if err != nil {
			return nil, events.Internal("record dispute", err)
		}
		updated, err := o.DB.SumIntentRefunds(ctx, intent.ID)
		if err != nil {
			return nil, err
		}
		if updated.TransactionID() == "" && updated.Status.Open() {
			return updated, nil // nothing happened yet
		}
		return updated, o.Events.Save(ctx, &outbox, events.Payment(updated, payload))
	})
	if err != nil {
		return nil, err
	}
	o.Events.Send(ctx, &outbox)
	return updated, nil
}

// recordRefunds matches the provider's refunds with ours. One we didn't ask
// for was made on the provider's own site, and is recorded too.
func (o *Operations) recordRefunds(ctx context.Context, intent *models.Intent, outbox *events.Outbox) error {
	if len(intent.ProviderRefunds) == 0 {
		return nil
	}
	ours, err := o.refunds(ctx, intent.ID)
	if err != nil {
		return err
	}
	for _, theirs := range intent.ProviderRefunds {
		known := slices.IndexFunc(ours, func(r models.Refund) bool { return r.ProviderRefundID != nil && *r.ProviderRefundID == theirs.ID })
		if known >= 0 {
			if ours[known].FeeCents != theirs.FeeCents {
				// Now it's known how much of our cut went back.
				_, err = o.DB.SucceedRefund(ctx, sqlc.SucceedRefundParams{ID: ours[known].ID, ProviderRefundID: &theirs.ID, FeeCents: theirs.FeeCents})
				if err != nil {
					return err
				}
			}
			continue
		}
		var recorded *models.Refund
		waiting := slices.IndexFunc(ours, func(r models.Refund) bool {
			return r.Status != models.RefundStatusFailed && r.ProviderRefundID == nil && r.AmountCents == theirs.AmountCents
		})
		if waiting >= 0 {
			recorded, err = o.DB.SucceedRefund(ctx, sqlc.SucceedRefundParams{ID: ours[waiting].ID, ProviderRefundID: &theirs.ID, FeeCents: theirs.FeeCents})
			ours[waiting].ProviderRefundID = &theirs.ID
		} else {
			recorded, err = o.saveRefund(ctx, models.Refund{
				IntentID: intent.ID, AmountCents: theirs.AmountCents, FeeCents: theirs.FeeCents, Status: models.RefundStatusSucceeded,
				RequestedByKind: "provider", ProviderRefundID: &theirs.ID,
			})
			if err == nil {
				err = o.Audit.Record(ctx, refunded(intent, recorded))
			}
		}
		if err == nil {
			err = o.Events.Save(ctx, outbox, events.Refund(intent, recorded))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CheckRefundArgs asks again about a refund nobody knows the end of.
type CheckRefundArgs struct {
	RefundID uuid.UUID `json:"refund_id"`
}

func (CheckRefundArgs) Kind() string { return "refund.check" }

func (o *Operations) CheckRefund(ctx context.Context, args CheckRefundArgs) error {
	refund, err := o.DB.GetRefund(ctx, args.RefundID)
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	if err != nil || refund.Status != models.RefundStatusPending {
		return err
	}
	intent, err := o.DB.GetIntentByID(ctx, refund.IntentID)
	if err != nil {
		return err
	}
	_, err = o.sendRefund(ctx, intent, refund)
	return err
}

// sweepRefunds queues the refunds whose check got lost.
func (o *Operations) sweepRefunds(ctx context.Context) error {
	stale, err := o.DB.ListStalePendingRefunds(ctx, sqlc.ListStalePendingRefundsParams{Before: time.Now().Add(-time.Hour), MaxRows: sweepBatch})
	for _, id := range stale {
		err = errors.Join(err, o.Jobs.Enqueue(ctx, CheckRefundArgs{RefundID: id}))
	}
	return err
}
