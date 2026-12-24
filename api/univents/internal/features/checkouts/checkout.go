package checkouts

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"univents/errs"
	"univents/internal/jobs"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// reservationDuration is the hold window shared by purchase expires_at and the
// expiry job delay.
const reservationDuration = 10*time.Minute + time.Second

const currencyBRL = "BRL"

// CreateEditionCheckout reserves the cart in a transaction and, for paid
// orders, creates a Payssage intent and attaches it in a second transaction.
// Paid purchases stay pending until confirmed by webhook; free orders confirm
// immediately. Prices are never trusted from the client: the server
// recomputes them from the DB inside the transaction.
func (o *Operations) CreateEditionCheckout(ctx context.Context, caller *idx.Identity, editionID uuid.UUID, body models.CreateCheckoutRequest) (*models.CheckoutResultView, error) {
	edition, err := o.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return nil, err
	}
	if edition.IsDraft {
		return nil, errs.ErrEditionNotPublished
	}
	event, err := o.DB.GetEventByID(ctx, edition.EventID)
	if err != nil {
		return nil, err
	}

	err = validateLines(body.Items)
	if err != nil {
		return nil, err
	}
	err = o.resolveAttendees(ctx, caller.Sub.ID, body.Items)
	if err != nil {
		return nil, err
	}

	res, err := o.reserve(ctx, editionID, caller.Sub.ID, body)
	if err != nil {
		return nil, err
	}
	o.Changes.Stock(ctx, editionID, purchasing.ItemIDs(res.items)...)

	if res.free() {
		o.Changes.Purchase(ctx, res.purchase)
		return res.view(), nil
	}
	if event.PayssageSellerID == nil || event.PayssagePublicKey == nil {
		o.revert(ctx, res)
		return nil, errs.ErrNoPaymentConfig
	}
	err = validatePayment(body)
	if err != nil {
		o.revert(ctx, res)
		return nil, err
	}

	intent, err := o.Payssage.Checkout(ctx, o.WalletID, buildIntentRequest(res, body, *event.PayssageSellerID))
	if err != nil {
		o.revert(ctx, res)
		return nil, mapPayssageError(err)
	}

	qr, qrBase64 := pixQR(intent.ProviderData)
	res.purchase, err = o.DB.AttachIntentToPurchase(ctx, sqlc.AttachIntentToPurchaseParams{
		ID:               res.purchase.ID,
		PayssageSellerID: &intent.SellerID,
		PayssageIntentID: &intent.ID,
		QrCode:           qr,
		QrCodeBase64:     qrBase64,
	})
	if err != nil {
		o.cancelIntentBestEffort(ctx, intent.ID)
		return nil, err
	}
	return res.view(), nil
}

// reservation is a cart held for its buyer.
type reservation struct {
	purchase   *models.Purchase
	items      []models.PurchaseItem
	lines      []pricedLine
	wsToken    string
	wsTokenExp time.Time
}

type pricedLine struct {
	models.CheckoutItem

	UnitPrice int64
	Name      string
}

func (r *reservation) free() bool { return r.purchase.TotalCents == 0 }

func (r *reservation) view() *models.CheckoutResultView {
	return &models.CheckoutResultView{
		PurchaseView:     purchasing.View(r.purchase, r.items),
		WsToken:          r.wsToken,
		WsTokenExpiresAt: &r.wsTokenExp,
	}
}

func outOfStockError(itemIDs []uuid.UUID) error {
	fields := make([]fielderr.Field, 0, len(itemIDs))
	for _, id := range itemIDs {
		fields = append(fields, fielderr.Field{Field: "items", Message: "not enough stock for item " + id.String()})
	}
	return fielderr.Wrap(errs.ErrItemsUnavailable, fields...)
}

func itemError(err error, line models.CheckoutItem) error {
	return fielderr.On(err, fmt.Sprintf("items[].%s", line.ItemType), line.ItemID.String())
}

// enqueueExpiry schedules purchases.expire inside the checkout transaction,
// delayed to the purchase's deadline.
func (o *Operations) enqueueExpiry(ctx context.Context, purchase *models.Purchase) error {
	err := o.Jobs.EnqueueAfter(ctx, jobs.ExpirePurchaseArgs{PurchaseID: purchase.ID}, time.Until(purchase.ExpiresAt))
	if err != nil {
		return fmt.Errorf("checkout: enqueue expiry: %w", err)
	}
	return nil
}

// revert best-effort cancels a pending purchase when intent creation fails,
// freeing its stock.
func (o *Operations) revert(ctx context.Context, res *reservation) {
	var cancelled *models.Purchase
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		cancelled, err = o.DB.UpdatePurchaseStatusIf(ctx, sqlc.UpdatePurchaseStatusIfParams{
			ID: res.purchase.ID, FromStatus: models.PurchaseStatusPending, ToStatus: models.PurchaseStatusCancelled,
		})
		if err != nil || cancelled == nil {
			return err
		}
		_, err = purchasing.Move(ctx, o.DB, res.items, models.RegistrationStatusCancelled, models.ProductPurchaseStatusCancelled)
		return err
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "checkout: revert failed after intent creation error",
			slog.String("purchase_id", res.purchase.ID.String()),
			telemetry.Err(err))
		return
	}
	if cancelled == nil {
		return
	}
	o.Changes.Stock(ctx, cancelled.EditionID, purchasing.ItemIDs(res.items)...)
	o.Changes.Purchase(ctx, cancelled)
}
