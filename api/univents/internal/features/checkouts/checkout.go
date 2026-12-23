package checkouts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"univents/errs"
	"univents/internal/features/checkouts/jobs"
	"univents/internal/notify"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/telemetry"
)

// reservationDuration is the hold window shared by purchase expires_at and the
// expiry job delay.
const reservationDuration = 10*time.Minute + time.Second

const currencyBRL = "BRL"

// CheckoutInput is the domain form of the createEditionCheckout request.
// Prices are never trusted from the client — the server recomputes them
// from the DB inside the transaction.
type CheckoutInput struct {
	PaymentMethod   models.CheckoutPaymentMethod
	CardToken       *string
	PaymentMethodID *string
	IssuerID        *string
	Installments    *int
	Payer           Payer
	Items           []CheckoutLine
}

// Payer is the payer identity passed through to the provider (MercadoPago
// requires email + CPF/CNPJ identification).
type Payer struct {
	Email                string
	IdentificationType   string
	IdentificationNumber string
}

type CheckoutLine struct {
	ItemType models.PurchaseItemType
	ItemID   uuid.UUID
	Quantity int
	Attendee *Attendee
}

// Attendee identifies a ticket recipient. Email is required; UserID is
// resolved against IdentityX at checkout and left nil for email-only gifts.
type Attendee struct {
	UserID *uuid.UUID
	Email  string
	Name   string
}

// CheckoutResult is what a successful checkout hands back: the created
// purchase (mirroring the shared Purchase read shape) plus the one-time WS
// handshake token so the front can open the socket immediately.
type CheckoutResult struct {
	PurchaseID       uuid.UUID
	EditionID        uuid.UUID
	Status           models.PurchaseStatus
	StatusReason     *string
	TotalCents       int64
	Currency         string
	PaymentMethod    *string
	PayssageIntentID *uuid.UUID
	QRCode           *string
	QRCodeBase64     *string
	ExpiresAt        time.Time
	CreatedAt        time.Time
	Items            []models.PurchaseItem
	WsToken          string
	WsTokenExpiresAt time.Time
}

// Checkout reserves the cart in a transaction and, for paid orders, creates a
// Payssage intent and attaches it in a second transaction. Paid purchases stay
// pending until confirmed by webhook; free orders confirm immediately.
func (o *Operations) Checkout(ctx context.Context, editionID, purchaserID uuid.UUID, in CheckoutInput) (*CheckoutResult, error) {
	edition, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}
	if edition.IsDraft {
		return nil, errs.ErrEditionNotPublished
	}
	event, err := o.Events.GetByID(ctx, edition.EventID)
	if err != nil {
		return nil, err
	}

	lines, err := o.validateLines(in.Items)
	if err != nil {
		return nil, err
	}

	lines, err = o.resolveAttendees(ctx, purchaserID, lines)
	if err != nil {
		return nil, err
	}

	res, err := o.reserve(ctx, editionID, purchaserID, lines, in)
	if err != nil {
		return nil, err
	}

	o.notifyStock(ctx, res.purchase, res.items)

	if res.free {
		o.notifyPurchase(ctx, res.purchase, models.PurchaseStatusApproved)
		return o.result(res), nil
	}
	if event.PayssageSellerID == nil || event.PayssagePublicKey == nil {
		o.revert(ctx, res.purchase, res.items)
		return nil, errs.ErrNoPaymentConfig
	}
	err = o.validatePayment(in)
	if err != nil {
		o.revert(ctx, res.purchase, res.items)
		return nil, err
	}

	intent, err := o.Payssage.Checkout(ctx, o.WalletID, o.buildIntentRequest(res.purchase, in, *event.PayssageSellerID, res.priced))
	if err != nil {
		o.revert(ctx, res.purchase, res.items)
		return nil, mapPayssageError(err)
	}

	err = o.attachIntent(ctx, res, intent)
	if err != nil {
		o.cancelIntentBestEffort(ctx, intent.ID)
		return nil, err
	}

	return o.result(res), nil
}

func (o *Operations) result(res *reservation) *CheckoutResult {
	return &CheckoutResult{
		PurchaseID:       res.purchase.ID,
		EditionID:        res.purchase.EditionID,
		Status:           res.purchase.Status,
		StatusReason:     res.purchase.StatusReason,
		TotalCents:       res.purchase.TotalCents,
		Currency:         res.purchase.Currency,
		PaymentMethod:    res.purchase.PaymentMethod,
		PayssageIntentID: res.purchase.PayssageIntentID,
		QRCode:           res.purchase.QRCode,
		QRCodeBase64:     res.purchase.QRCodeBase64,
		ExpiresAt:        res.purchase.ExpiresAt,
		CreatedAt:        res.purchase.CreatedAt,
		Items:            res.items,
		WsToken:          res.wsToken,
		WsTokenExpiresAt: res.wsTokenExp,
	}
}

type reservation struct {
	purchase   *models.Purchase
	items      []models.PurchaseItem
	priced     []pricedLine
	wsToken    string
	wsTokenExp time.Time
	free       bool
}

type pricedLine struct {
	Line      CheckoutLine
	UnitPrice int64
	Base      *int
	Name      string
}

func outOfStockError(itemIDs []uuid.UUID) error {
	fields := make([]fielderr.Field, 0, len(itemIDs))
	for _, id := range itemIDs {
		fields = append(fields, fielderr.Field{Field: "items", Message: "not enough stock for item " + id.String()})
	}
	return fielderr.Wrap(errs.ErrItemsUnavailable, fields...)
}

func itemNotInEditionError(line CheckoutLine) error {
	return fielderr.On(errs.ErrItemNotInEdition, fmt.Sprintf("items[].%s", line.ItemType), line.ItemID.String())
}

// mapItemLoadError maps missing locked items to a 400 validation error.
func (o *Operations) mapItemLoadError(err error, line CheckoutLine) error {
	if errors.Is(err, database.ErrNotFound) {
		return fielderr.On(errs.ErrUnknownItem, fmt.Sprintf("items[].%s", line.ItemType), line.ItemID.String())
	}
	return err
}

// giftEmailDelay holds the gift email back long enough for the confirming
// tx to commit: it is enqueued inside the tx, before commit.
const giftEmailDelay = 30 * time.Second

// enqueueGiftEmail schedules the gifted-ticket email for an accountless
// recipient inside the confirming transaction. Account holders are skipped.
func (o *Operations) enqueueGiftEmail(ctx context.Context, reg *models.Registration) {
	if reg.AttendeeUserID != nil {
		return
	}
	err := o.Jobs.EnqueueAfter(ctx, jobs.SendGiftEmailArgs{RegistrationID: reg.ID}, giftEmailDelay)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "checkout: failed to enqueue gift email",
			slog.String("registration_id", reg.ID.String()),
			telemetry.Err(err))
	}
}

// enqueueExpiry schedules purchases.expire inside the checkout transaction,
// delayed to expiresAt.
func (o *Operations) enqueueExpiry(ctx context.Context, purchaseID uuid.UUID, expiresAt time.Time) error {
	err := o.Jobs.EnqueueAfter(ctx, jobs.ExpirePurchaseArgs{PurchaseID: purchaseID}, time.Until(expiresAt))
	if err != nil {
		return fmt.Errorf("checkout: enqueue expiry: %w", err)
	}
	return nil
}

// notifyStock publishes affected item IDs so the SSE relay refreshes stock.
func (o *Operations) notifyStock(ctx context.Context, purchase *models.Purchase, items []models.PurchaseItem) {
	stock := notify.StockNotification{Kind: notify.KindStock, EditionID: purchase.EditionID}
	for _, item := range items {
		stock.ItemIDs = append(stock.ItemIDs, item.ItemID)
	}
	o.publish(ctx, stock)
}

func (o *Operations) notifyPurchase(ctx context.Context, purchase *models.Purchase, status models.PurchaseStatus) {
	o.publish(ctx, notify.PurchaseNotification{
		Kind:       notify.KindPurchase,
		EditionID:  purchase.EditionID,
		PurchaseID: purchase.ID,
		Status:     string(status),
	})
}

func (o *Operations) publish(ctx context.Context, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "checkout: marshal notifier payload",
			slog.String("channel", channelUniventsChanges),
			telemetry.Err(err))
		return
	}
	err = o.Notifier.Notify(ctx, channelUniventsChanges, string(raw))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "checkout: publish to notifier",
			slog.String("channel", channelUniventsChanges),
			slog.String("payload", string(raw)),
			telemetry.Err(err))
	}
}

// revert best-effort cancels a pending purchase when intent creation fails,
// freeing its stock.
func (o *Operations) revert(ctx context.Context, purchase *models.Purchase, items []models.PurchaseItem) {
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		updated, err := o.Purchases.UpdateStatusIf(ctx, purchase.ID,
			models.PurchaseStatusPending, models.PurchaseStatusCancelled, nil)
		if err != nil {
			return err
		}
		if updated == nil {
			return nil
		}
		return o.flipCancelled(ctx, items)
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "checkout: revert failed after intent creation error",
			slog.String("purchase_id", purchase.ID.String()),
			telemetry.Err(err))
		return
	}
	o.notifyStock(ctx, purchase, items)
	o.notifyPurchase(ctx, purchase, models.PurchaseStatusCancelled)
}

func (o *Operations) flipCancelled(ctx context.Context, items []models.PurchaseItem) error {
	var regIDs, ppIDs []uuid.UUID
	for _, item := range items {
		switch item.ItemType {
		case models.PurchaseItemTypeTicket:
			if item.RegistrationID != nil {
				regIDs = append(regIDs, *item.RegistrationID)
			}
		case models.PurchaseItemTypeProduct:
			if item.ProductPurchaseID != nil {
				ppIDs = append(ppIDs, *item.ProductPurchaseID)
			}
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
	return nil
}
