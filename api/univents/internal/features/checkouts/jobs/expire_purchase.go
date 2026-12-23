package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"

	"univents/internal/notify"
	"univents/models"
	"univents/ports"
)

// ExpirePurchaseArgs expires a pending purchase at its deadline without
// cancelling the Payssage intent (PIX self-expires; late card approval is
// handled by webhook).
type ExpirePurchaseArgs struct {
	PurchaseID uuid.UUID `json:"purchase_id"`
}

func (ExpirePurchaseArgs) Kind() string { return "purchases.expire" }

type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

// ExpirePurchaseWorker idempotently expires pending purchases, freeing stock
// and publishing notifications.
type ExpirePurchaseWorker struct {
	purchases        ports.PurchaseRepo
	registrations    ports.RegistrationRepo
	productPurchases ports.ProductPurchaseRepo
	notifier         Notifier
	tx               database.TxRunner
}

func NewExpirePurchaseWorker(
	purchases ports.PurchaseRepo,
	registrations ports.RegistrationRepo,
	productPurchases ports.ProductPurchaseRepo,
	notifier Notifier,
	tx database.TxRunner,
) *ExpirePurchaseWorker {
	return &ExpirePurchaseWorker{
		purchases:        purchases,
		registrations:    registrations,
		productPurchases: productPurchases,
		notifier:         notifier,
		tx:               tx,
	}
}

func (w *ExpirePurchaseWorker) Work(ctx context.Context, args ExpirePurchaseArgs) error {
	purchase, err := w.purchases.GetByID(ctx, args.PurchaseID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil
		}
		return err
	}
	if purchase.Status != models.PurchaseStatusPending {
		telemetry.Log().InfoContext(ctx, "expiry: purchase not pending — no-op",
			slog.String("purchase_id", purchase.ID.String()),
			slog.String("status", string(purchase.Status)))
		return nil
	}

	items, err := w.purchases.ListItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return err
	}

	var stockIDs []uuid.UUID
	for _, item := range items {
		stockIDs = append(stockIDs, item.ItemID)
	}

	err = w.tx.WithinTx(ctx, func(ctx context.Context) error {
		updated, err := w.purchases.UpdateStatusIf(ctx, purchase.ID,
			models.PurchaseStatusPending, models.PurchaseStatusExpired, nil)
		if err != nil {
			return err
		}
		if updated == nil {
			return nil
		}
		return w.flipExpired(ctx, items)
	})
	if err != nil {
		return err
	}

	w.notify(ctx, purchase, stockIDs)
	return nil
}

func (w *ExpirePurchaseWorker) flipExpired(ctx context.Context, items []models.PurchaseItem) error {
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
		_, err := w.registrations.UpdateStatusBatch(ctx, regIDs, models.RegistrationStatusExpired, nil)
		if err != nil {
			return err
		}
	}
	if len(ppIDs) > 0 {
		_, err := w.productPurchases.UpdateProductPurchaseStatuses(ctx, ppIDs, models.ProductPurchaseStatusExpired, nil)
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *ExpirePurchaseWorker) notify(ctx context.Context, purchase *models.Purchase, stockIDs []uuid.UUID) {
	stock := notify.StockNotification{Kind: notify.KindStock, EditionID: purchase.EditionID, ItemIDs: stockIDs}
	w.publish(ctx, stock)
	w.publish(ctx, notify.PurchaseNotification{
		Kind:       notify.KindPurchase,
		EditionID:  purchase.EditionID,
		PurchaseID: purchase.ID,
		Status:     string(models.PurchaseStatusExpired),
	})
}

func (w *ExpirePurchaseWorker) publish(ctx context.Context, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "expiry: marshal notifier payload",
			slog.String("channel", notify.Channel),
			telemetry.Err(err))
		return
	}
	err = w.notifier.Notify(ctx, notify.Channel, string(raw))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "expiry: publish to notifier",
			slog.String("channel", notify.Channel),
			slog.String("payload", string(raw)),
			telemetry.Err(err))
	}
}
