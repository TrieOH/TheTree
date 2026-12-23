package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"
	"univents/errs"
	"univents/internal/features/checkouts/jobs"
	"univents/internal/notify"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Badges interface {
	EmitForConfirmedRegistration(ctx context.Context, registrationID uuid.UUID) (*models.BadgeEmission, error)
	RevokeForRegistration(ctx context.Context, registrationID uuid.UUID, reason string) error
}

type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

type Jobs interface {
	EnqueueAfter(ctx context.Context, job libjobs.Job, delay time.Duration) error
}

const channelUniventsChanges = notify.Channel

type Deps struct {
	Purchases        ports.PurchaseRepo
	Registrations    ports.RegistrationRepo
	ProductPurchases ports.ProductPurchaseRepo
	TicketTypes      ports.TicketTypeRepo
	Products         ports.ProductRepo
	Badges           Badges
	Notifier         Notifier
	Jobs             Jobs
	Tx               database.TxRunner
	Secret           string
}

type Operations struct {
	Deps

	cardRaceWait time.Duration
}

func New(d Deps) *Operations {
	return &Operations{
		Deps:         d,
		cardRaceWait: time.Second,
	}
}

func (o *Operations) SetCardRaceWait(d time.Duration) { o.cardRaceWait = d }

type ReceiveInput struct {
	IntentID     uuid.UUID
	EventType    string
	RawBody      []byte
	Signature    string
	StatusReason *string
}

// statusReasonRefundedAfterExpiry marks a late approval that could not be
// honored because stock was no longer available.
const statusReasonRefundedAfterExpiry = "refunded_after_expiry"

func (o *Operations) approve(ctx context.Context, purchase *models.Purchase) error {
	switch purchase.Status {
	case models.PurchaseStatusApproved:
		return nil
	case models.PurchaseStatusPending:
		return o.approvePending(ctx, purchase)
	case models.PurchaseStatusExpired:
		return o.lateApprove(ctx, purchase)
	default:
		telemetry.Log().WarnContext(ctx, "webhook: approval for terminal purchase ignored",
			slog.String("purchase_id", purchase.ID.String()),
			slog.String("status", string(purchase.Status)))
		return nil
	}
}

func (o *Operations) approvePending(ctx context.Context, purchase *models.Purchase) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		updated, err := o.Purchases.UpdateStatusIf(ctx, purchase.ID,
			models.PurchaseStatusPending, models.PurchaseStatusApproved, nil)
		if err != nil {
			return err
		}
		if updated == nil {
			return nil
		}
		return o.flipConfirmed(ctx, updated)
	})
}

// lateApprove handles an approval arriving after expiry: locks item rows,
// re-checks availability, and either approves the purchase or keeps it expired
// with statusReasonRefundedAfterExpiry.
func (o *Operations) lateApprove(ctx context.Context, purchase *models.Purchase) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		items, err := o.Purchases.ListItemsByPurchase(ctx, purchase.ID)
		if err != nil {
			return err
		}
		err = o.lockItems(ctx, items)
		if err != nil {
			return err
		}
		availability, err := o.Purchases.Availability(ctx, purchase.EditionID)
		if err != nil {
			return err
		}

		if !fullyAvailable(items, availability) {
			reason := new(statusReasonRefundedAfterExpiry)
			updated, err := o.Purchases.UpdateStatus(ctx, purchase.ID, models.PurchaseStatusExpired, reason)
			if err != nil {
				return err
			}
			o.notify(ctx, updated, items, models.PurchaseStatusExpired)
			telemetry.Log().ErrorContext(ctx, "webhook: late approval without full stock — refund deferred (D1), manual reconciliation needed",
				slog.String("purchase_id", purchase.ID.String()),
				slog.String("intent_id", intentIDString(purchase)),
				slog.String("edition_id", purchase.EditionID.String()))
			return nil
		}

		updated, err := o.Purchases.UpdateStatusIf(ctx, purchase.ID,
			models.PurchaseStatusExpired, models.PurchaseStatusApproved, nil)
		if err != nil {
			return err
		}
		if updated == nil {
			return nil
		}
		return o.flipConfirmed(ctx, updated)
	})
}

// lockItems locks item rows FOR UPDATE in checkout's order (item type, then ID)
// to prevent deadlocks with concurrent checkouts.
func (o *Operations) lockItems(ctx context.Context, items []models.PurchaseItem) error {
	sorted := append([]models.PurchaseItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ItemType != sorted[j].ItemType {
			return sorted[i].ItemType < sorted[j].ItemType
		}
		return sorted[i].ItemID.String() < sorted[j].ItemID.String()
	})

	var ticketIDs, variantIDs []uuid.UUID
	seen := make(map[uuid.UUID]bool, len(sorted))
	for _, item := range sorted {
		if seen[item.ItemID] {
			continue
		}
		seen[item.ItemID] = true
		switch item.ItemType {
		case models.PurchaseItemTypeTicket:
			ticketIDs = append(ticketIDs, item.ItemID)
		case models.PurchaseItemTypeProduct:
			variantIDs = append(variantIDs, item.ItemID)
		}
	}
	if len(ticketIDs) > 0 {
		_, err := o.TicketTypes.GetByIDsForUpdate(ctx, ticketIDs)
		if err != nil {
			return err
		}
	}
	if len(variantIDs) > 0 {
		_, err := o.Products.GetVariantsByIDsForUpdate(ctx, variantIDs)
		if err != nil {
			return err
		}
	}
	return nil
}

func (o *Operations) flipConfirmed(ctx context.Context, purchase *models.Purchase) error {
	items, err := o.Purchases.ListItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return err
	}

	var regIDs, ppIDs []uuid.UUID
	for _, item := range items {
		switch item.ItemType {
		case models.PurchaseItemTypeTicket:
			if item.RegistrationID == nil {
				telemetry.Log().WarnContext(ctx, "webhook: ticket item without registration",
					slog.String("purchase_id", purchase.ID.String()))
				continue
			}
			regIDs = append(regIDs, *item.RegistrationID)
		case models.PurchaseItemTypeProduct:
			if item.ProductPurchaseID == nil {
				telemetry.Log().WarnContext(ctx, "webhook: product item without product_purchase",
					slog.String("purchase_id", purchase.ID.String()))
				continue
			}
			ppIDs = append(ppIDs, *item.ProductPurchaseID)
		}
	}

	if len(regIDs) > 0 {
		regs, err := o.Registrations.UpdateStatusBatch(ctx, regIDs, models.RegistrationStatusConfirmed, nil)
		if err != nil {
			return err
		}
		for i := range regs {
			reg := &regs[i]
			_, err = o.Badges.EmitForConfirmedRegistration(ctx, reg.ID)
			if err != nil {
				return err
			}
			o.enqueueGiftEmail(ctx, reg)
		}
	}
	if len(ppIDs) > 0 {
		_, err := o.ProductPurchases.UpdateProductPurchaseStatuses(ctx, ppIDs, models.ProductPurchaseStatusConfirmed, nil)
		if err != nil {
			return err
		}
	}

	o.notify(ctx, purchase, items, models.PurchaseStatusApproved)
	return nil
}

// giftEmailDelay delays the gift email job until after the approve tx commits.
const giftEmailDelay = 30 * time.Second

// enqueueGiftEmail schedules a gift email for accountless recipients (attendee_user_id NULL).
func (o *Operations) enqueueGiftEmail(ctx context.Context, reg *models.Registration) {
	if reg.AttendeeUserID != nil {
		return
	}
	err := o.Jobs.EnqueueAfter(ctx, jobs.SendGiftEmailArgs{RegistrationID: reg.ID}, giftEmailDelay)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "webhook: failed to enqueue gift email",
			slog.String("registration_id", reg.ID.String()),
			telemetry.Err(err))
	}
}

func fullyAvailable(items []models.PurchaseItem, availability []models.ItemAvailability) bool {
	stock := make(map[uuid.UUID]models.ItemAvailability, len(availability))
	for _, a := range availability {
		stock[a.ItemID] = a
	}
	requested := make(map[uuid.UUID]int64, len(items))
	for _, item := range items {
		requested[item.ItemID] += int64(item.Quantity)
	}
	for id, qty := range requested {
		a, ok := stock[id]
		if !ok {
			return false
		}
		if a.BaseQuantity == nil {
			continue
		}
		if int64(*a.BaseQuantity)-a.ReservedQuantity < qty {
			return false
		}
	}
	return true
}

// notify publishes stock delta and purchase status notifications (best-effort).
func (o *Operations) notify(ctx context.Context, purchase *models.Purchase, items []models.PurchaseItem, status models.PurchaseStatus) {
	stock := stockNotification(purchase, items)
	o.publish(ctx, stock)
	o.publish(ctx, notify.PurchaseNotification{
		Kind:       notify.KindPurchase,
		EditionID:  purchase.EditionID,
		PurchaseID: purchase.ID,
		Status:     string(status),
	})
}

func stockNotification(purchase *models.Purchase, items []models.PurchaseItem) notify.StockNotification {
	stock := notify.StockNotification{Kind: notify.KindStock, EditionID: purchase.EditionID}
	for _, item := range items {
		stock.ItemIDs = append(stock.ItemIDs, item.ItemID)
	}
	return stock
}

func (o *Operations) publish(ctx context.Context, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "webhook: marshal notifier payload",
			slog.String("channel", channelUniventsChanges),
			telemetry.Err(err))
		return
	}
	err = o.Notifier.Notify(ctx, channelUniventsChanges, string(raw))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "webhook: publish to notifier",
			slog.String("channel", channelUniventsChanges),
			slog.String("payload", string(raw)),
			telemetry.Err(err))
	}
}

func intentIDString(purchase *models.Purchase) string {
	if purchase.PayssageIntentID == nil {
		return ""
	}
	return purchase.PayssageIntentID.String()
}

// cancel transitions a pending purchase to a terminal failure status (failed,
// rejected, or cancelled) and cancels its materialized rows.
func (o *Operations) cancel(ctx context.Context, purchase *models.Purchase, to models.PurchaseStatus, reason *string) error {
	if purchase.Status != models.PurchaseStatusPending {
		telemetry.Log().InfoContext(ctx, "webhook: failure for non-pending purchase ignored",
			slog.String("purchase_id", purchase.ID.String()),
			slog.String("status", string(purchase.Status)))
		return nil
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		updated, err := o.Purchases.UpdateStatusIf(ctx, purchase.ID,
			models.PurchaseStatusPending, to, reason)
		if err != nil {
			return err
		}
		if updated == nil {
			return nil
		}
		return o.flipCancelled(ctx, updated, to)
	})
}

func (o *Operations) flipCancelled(ctx context.Context, purchase *models.Purchase, to models.PurchaseStatus) error {
	items, err := o.Purchases.ListItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return err
	}

	var regIDs, ppIDs []uuid.UUID
	for _, item := range items {
		switch item.ItemType {
		case models.PurchaseItemTypeTicket:
			if item.RegistrationID == nil {
				telemetry.Log().WarnContext(ctx, "webhook: ticket item without registration",
					slog.String("purchase_id", purchase.ID.String()))
				continue
			}
			regIDs = append(regIDs, *item.RegistrationID)
		case models.PurchaseItemTypeProduct:
			if item.ProductPurchaseID == nil {
				telemetry.Log().WarnContext(ctx, "webhook: product item without product_purchase",
					slog.String("purchase_id", purchase.ID.String()))
				continue
			}
			ppIDs = append(ppIDs, *item.ProductPurchaseID)
		}
	}
	if len(regIDs) > 0 {
		_, err := o.Registrations.UpdateStatusBatch(ctx, regIDs, models.RegistrationStatusCancelled, nil)
		if err != nil {
			return err
		}
	}
	if len(ppIDs) > 0 {
		_, err := o.ProductPurchases.UpdateProductPurchaseStatuses(ctx, ppIDs, models.ProductPurchaseStatusCancelled, nil)
		if err != nil {
			return err
		}
	}

	o.notify(ctx, purchase, items, to)
	return nil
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
		return o.approve(ctx, purchase)
	case eventFailed:
		return o.cancel(ctx, purchase, models.PurchaseStatusFailed, input.StatusReason)
	case eventRejected:
		return o.cancel(ctx, purchase, models.PurchaseStatusRejected, input.StatusReason)
	case eventCancelled:
		return o.cancel(ctx, purchase, models.PurchaseStatusCancelled, input.StatusReason)
	case eventPending:
		return nil
	case eventRefunded:
		return o.refund(ctx, purchase)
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

// findPurchase looks up the purchase by intent ID, waiting once for an
// in-flight checkout commit if not yet visible.
func (o *Operations) findPurchase(ctx context.Context, intentID uuid.UUID) (*models.Purchase, error) {
	purchase, err := o.Purchases.GetByIntentID(ctx, intentID)
	if err == nil {
		return purchase, nil
	}
	if !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}

	telemetry.Log().InfoContext(ctx, "webhook: intent not found — waiting for checkout commit (D3)",
		slog.String("intent_id", intentID.String()))
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("webhook processing cancelled: %w", ctx.Err())
	case <-time.After(o.cardRaceWait):
	}

	purchase, err = o.Purchases.GetByIntentID(ctx, intentID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			telemetry.Log().ErrorContext(ctx, "webhook: intent never correlated to a purchase (unknown intent or broken checkout)",
				slog.String("intent_id", intentID.String()))
			return nil, fmt.Errorf("purchase not found for intent %s", intentID)
		}
		return nil, err
	}
	return purchase, nil
}

// refund transitions an approved purchase to refunded, cancels its materialized
// rows, and revokes emitted badges.
func (o *Operations) refund(ctx context.Context, purchase *models.Purchase) error {
	if purchase.Status != models.PurchaseStatusApproved {
		telemetry.Log().InfoContext(ctx, "webhook: refund for non-approved purchase ignored",
			slog.String("purchase_id", purchase.ID.String()),
			slog.String("status", string(purchase.Status)))
		return nil
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		updated, err := o.Purchases.UpdateStatusIf(ctx, purchase.ID,
			models.PurchaseStatusApproved, models.PurchaseStatusRefunded, nil)
		if err != nil {
			return err
		}
		if updated == nil {
			return nil
		}
		return o.flipRefunded(ctx, updated)
	})
}

// flipRefunded cancels materialized rows, revokes ticket badges, and publishes
// stock deltas without a purchase WS event.
func (o *Operations) flipRefunded(ctx context.Context, purchase *models.Purchase) error {
	items, err := o.Purchases.ListItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return err
	}

	var regIDs, ppIDs []uuid.UUID
	for _, item := range items {
		switch item.ItemType {
		case models.PurchaseItemTypeTicket:
			if item.RegistrationID == nil {
				telemetry.Log().WarnContext(ctx, "webhook: refunded ticket item without registration",
					slog.String("purchase_id", purchase.ID.String()))
				continue
			}
			regIDs = append(regIDs, *item.RegistrationID)
		case models.PurchaseItemTypeProduct:
			if item.ProductPurchaseID == nil {
				telemetry.Log().WarnContext(ctx, "webhook: refunded product item without product_purchase",
					slog.String("purchase_id", purchase.ID.String()))
				continue
			}
			ppIDs = append(ppIDs, *item.ProductPurchaseID)
		}
	}
	if len(regIDs) > 0 {
		_, err := o.Registrations.UpdateStatusBatch(ctx, regIDs, models.RegistrationStatusCancelled, nil)
		if err != nil {
			return err
		}
		for _, regID := range regIDs {
			err = o.Badges.RevokeForRegistration(ctx, regID, "refunded")
			if err != nil {
				return err
			}
		}
	}
	if len(ppIDs) > 0 {
		_, err := o.ProductPurchases.UpdateProductPurchaseStatuses(ctx, ppIDs, models.ProductPurchaseStatusCancelled, nil)
		if err != nil {
			return err
		}
	}

	o.notifyStockOnly(ctx, purchase, items)
	return nil
}

func (o *Operations) notifyStockOnly(ctx context.Context, purchase *models.Purchase, items []models.PurchaseItem) {
	stock := stockNotification(purchase, items)
	o.publish(ctx, stock)
}
