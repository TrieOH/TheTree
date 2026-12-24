package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"univents/errs"
	"univents/internal/features/badges"
	"univents/internal/jobs"
	"univents/internal/notify"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	DB      *sqlc.DB
	Badges  *badges.Operations
	Changes notify.Publisher
	Jobs    libjobs.DelayedEnqueuer
	Tx      database.TxRunner
	Secret  string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

type ReceiveInput struct {
	IntentID     uuid.UUID
	EventType    string
	RawBody      []byte
	Signature    string
	StatusReason *string
}

const (
	eventSucceeded = "payment.succeeded"
	eventApproved  = "payment.approved"
	eventFailed    = "payment.failed"
	eventRejected  = "payment.rejected"
	eventCancelled = "payment.cancelled"
	eventPending   = "payment.pending"
	eventRefunded  = "payment.refunded"
)

// Receive verifies the Payssage webhook signature, correlates the intent to a
// purchase, and dispatches on event type. Returning nil acknowledges with 204;
// returning an error triggers Payssage retries.
func (o *Operations) Receive(ctx context.Context, input ReceiveInput) error {
	if !o.validSignature(input) {
		telemetry.Log().WarnContext(ctx, "webhook: invalid signature",
			slog.String("intent_id", input.IntentID.String()))
		return errs.ErrInvalidPayssageWebhookSignature
	}

	purchase, err := o.findPurchase(ctx, input.IntentID)
	if err != nil {
		return err
	}

	switch input.EventType {
	case eventSucceeded, eventApproved:
		if purchase.Status == models.PurchaseStatusExpired {
			return o.lateApprove(ctx, purchase)
		}
		return o.move(ctx, purchase, models.PurchaseStatusPending, models.PurchaseStatusApproved, nil)
	case eventFailed:
		return o.move(ctx, purchase, models.PurchaseStatusPending, models.PurchaseStatusFailed, input.StatusReason)
	case eventRejected:
		return o.move(ctx, purchase, models.PurchaseStatusPending, models.PurchaseStatusRejected, input.StatusReason)
	case eventCancelled:
		return o.move(ctx, purchase, models.PurchaseStatusPending, models.PurchaseStatusCancelled, input.StatusReason)
	case eventRefunded:
		return o.move(ctx, purchase, models.PurchaseStatusApproved, models.PurchaseStatusRefunded, nil)
	case eventPending:
		return nil
	default:
		telemetry.Log().WarnContext(ctx, "webhook: unhandled event type",
			slog.String("event_type", input.EventType),
			slog.String("intent_id", input.IntentID.String()))
		return nil
	}
}

func (o *Operations) validSignature(input ReceiveInput) bool {
	mac := hmac.New(sha256.New, []byte(o.Secret))
	mac.Write(input.RawBody)
	return hmac.Equal([]byte(input.Signature), []byte(hex.EncodeToString(mac.Sum(nil))))
}

// cardRaceWait is how long a webhook waits for the checkout it is about: a
// card's payment can settle before the checkout stores its intent.
const cardRaceWait = time.Second

// findPurchase looks up the purchase by intent ID, waiting once for an
// in-flight checkout commit if not yet visible.
func (o *Operations) findPurchase(ctx context.Context, intentID uuid.UUID) (*models.Purchase, error) {
	purchase, err := o.DB.GetPurchaseByIntentID(ctx, &intentID)
	if !errors.Is(err, database.ErrNotFound) {
		return purchase, err
	}

	telemetry.Log().InfoContext(ctx, "webhook: intent not found — waiting for checkout commit (D3)",
		slog.String("intent_id", intentID.String()))
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("webhook processing cancelled: %w", ctx.Err())
	case <-time.After(cardRaceWait):
	}

	purchase, err = o.DB.GetPurchaseByIntentID(ctx, &intentID)
	if errors.Is(err, database.ErrNotFound) {
		telemetry.Log().ErrorContext(ctx, "webhook: intent never correlated to a purchase (unknown intent or broken checkout)",
			slog.String("intent_id", intentID.String()))
		return nil, fmt.Errorf("purchase not found for intent %s", intentID)
	}
	return purchase, err
}

// move takes a purchase from one status to another, with everything it
// bought. An event that arrives twice, or for a purchase in another status,
// does nothing.
func (o *Operations) move(ctx context.Context, purchase *models.Purchase, from, to models.PurchaseStatus, reason *string) error {
	if purchase.Status != from {
		telemetry.Log().InfoContext(ctx, "webhook: event for a purchase in another status ignored",
			slog.String("purchase_id", purchase.ID.String()),
			slog.String("status", string(purchase.Status)),
			slog.String("to", string(to)))
		return nil
	}
	return o.change(ctx, purchase, func(ctx context.Context, items []models.PurchaseItem) (*models.Purchase, error) {
		return o.settle(ctx, purchase, items, to, reason)
	})
}

// change applies a change to a purchase in a transaction, and then tells the
// WS hub and the SSE relay. Not before the commit: the relay would read the
// old stock.
func (o *Operations) change(ctx context.Context, purchase *models.Purchase, apply func(ctx context.Context, items []models.PurchaseItem) (*models.Purchase, error)) error {
	var items []models.PurchaseItem
	var changed *models.Purchase
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		items, err = o.DB.ListPurchaseItemsByPurchase(ctx, purchase.ID)
		if err != nil {
			return err
		}
		changed, err = apply(ctx, items)
		return err
	})
	if err != nil || changed == nil {
		return err
	}
	o.Changes.Stock(ctx, changed.EditionID, purchasing.ItemIDs(items)...)
	// Nobody holds a socket for a refund: it closed when the purchase resolved.
	if changed.Status != models.PurchaseStatusRefunded {
		o.Changes.Purchase(ctx, changed)
	}
	return nil
}

// settle flips the purchase, unless it left its status meanwhile, and gives
// what it bought the matching one: an approval confirms it, emitting the
// badges and gift emails, and anything else cancels it. A refund also revokes
// the badges.
func (o *Operations) settle(ctx context.Context, purchase *models.Purchase, items []models.PurchaseItem, to models.PurchaseStatus, reason *string) (*models.Purchase, error) {
	updated, err := o.DB.UpdatePurchaseStatusIf(ctx, sqlc.UpdatePurchaseStatusIfParams{
		ID: purchase.ID, FromStatus: purchase.Status, ToStatus: to, StatusReason: reason,
	})
	if err != nil || updated == nil {
		return nil, err
	}

	registration, product := models.RegistrationStatusCancelled, models.ProductPurchaseStatusCancelled
	if to == models.PurchaseStatusApproved {
		registration, product = models.RegistrationStatusConfirmed, models.ProductPurchaseStatusConfirmed
	}
	registrations, err := purchasing.Move(ctx, o.DB, items, registration, product)
	if err != nil {
		return nil, err
	}
	for i := range registrations {
		reg := &registrations[i]
		switch to { //nolint:exhaustive // a purchase that was never approved has no badges
		case models.PurchaseStatusApproved:
			jobs.EnqueueGiftEmail(ctx, o.Jobs, reg)
			_, err = o.Badges.EmitForConfirmedRegistration(ctx, reg.ID)
		case models.PurchaseStatusRefunded:
			err = o.Badges.RevokeForRegistration(ctx, reg.ID, "refunded")
		}
		if err != nil {
			return nil, err
		}
	}
	return updated, nil
}

// statusReasonRefundedAfterExpiry marks a late approval that could not be
// honored because stock was no longer available.
const statusReasonRefundedAfterExpiry = "refunded_after_expiry"

// lateApprove handles an approval arriving after expiry: locks item rows,
// re-checks availability, and either approves the purchase or keeps it expired
// with statusReasonRefundedAfterExpiry.
func (o *Operations) lateApprove(ctx context.Context, purchase *models.Purchase) error {
	return o.change(ctx, purchase, func(ctx context.Context, items []models.PurchaseItem) (*models.Purchase, error) {
		lines := make([]purchasing.Line, len(items))
		for i, item := range items {
			lines[i] = purchasing.Line{ItemType: item.ItemType, ItemID: item.ItemID, Quantity: item.Quantity}
		}
		_, _, err := purchasing.Lock(ctx, o.DB, lines)
		if err != nil {
			return nil, err
		}
		short, err := purchasing.Short(ctx, o.DB, purchase.EditionID, lines)
		if err != nil {
			return nil, err
		}
		if len(short) == 0 {
			return o.settle(ctx, purchase, items, models.PurchaseStatusApproved, nil)
		}

		telemetry.Log().ErrorContext(ctx, "webhook: late approval without full stock — refund deferred (D1), manual reconciliation needed",
			slog.String("purchase_id", purchase.ID.String()),
			slog.Any("intent_id", purchase.PayssageIntentID),
			slog.String("edition_id", purchase.EditionID.String()))
		return o.DB.UpdatePurchaseStatusIf(ctx, sqlc.UpdatePurchaseStatusIfParams{
			ID: purchase.ID, FromStatus: models.PurchaseStatusExpired, ToStatus: models.PurchaseStatusExpired,
			StatusReason: new(statusReasonRefundedAfterExpiry),
		})
	})
}
