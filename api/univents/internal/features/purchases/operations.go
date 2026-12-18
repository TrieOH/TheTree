// Package purchases is the purchases feature: its repo, handlers and
// operations. Build wires it.
//
// The operations serve the buyer's purchase history read (split 5):
// the authenticated user's purchases with their items, newest first.
// Strictly read-only — the webhook receiver (split 4) and the expiry
// worker (split 7) own status changes.
package purchases

import (
	"context"
	"univents/models"
	"univents/ports"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Purchases ports.PurchaseRepo
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// PurchaseDetail is one purchase with its items — the list entry shape.
type PurchaseDetail struct {
	Purchase models.Purchase
	Items    []models.PurchaseItem
}

// ListForUser returns the user's purchases newest first (the repo orders by
// created_at DESC), each with its items from the availability ledger (D4).
// No pagination yet (decision taken at review): the list is unbounded for
// now and pages later.
func (o *Operations) ListForUser(ctx context.Context, userID uuid.UUID) ([]PurchaseDetail, error) {
	list, err := o.Purchases.ListByPurchaser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return []PurchaseDetail{}, nil
	}

	purchaseIDs := make([]uuid.UUID, len(list))
	for i, purchase := range list {
		purchaseIDs[i] = purchase.ID
	}
	itemsByPurchase, err := o.Purchases.ListItemsByPurchases(ctx, purchaseIDs)
	if err != nil {
		return nil, err
	}

	out := make([]PurchaseDetail, 0, len(list))
	for _, purchase := range list {
		out = append(out, PurchaseDetail{Purchase: purchase, Items: itemsByPurchase[purchase.ID]})
	}
	return out, nil
}

// ListMyPurchases lists the authenticated user's purchases with their
// items, newest first. No pagination yet — the list is unbounded for now
// and pages later (decision taken at review).
func (o *Operations) ListMyPurchases(ctx context.Context) ([]models.PurchaseView, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	details, err := o.ListForUser(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	list := make([]models.PurchaseView, 0, len(details))
	for _, d := range details {
		list = append(list, toPurchase(d.Purchase, d.Items))
	}
	return list, nil
}

// toPurchase maps a purchase + its ledger rows to the shared wire shape.
func toPurchase(p models.Purchase, items []models.PurchaseItem) models.PurchaseView {
	return models.PurchaseView{
		PurchaseID:       p.ID,
		EditionID:        p.EditionID,
		Status:           p.Status,
		StatusReason:     p.StatusReason,
		TotalCents:       p.TotalCents,
		Currency:         p.Currency,
		PaymentMethod:    p.PaymentMethod,
		PayssageIntentID: p.PayssageIntentID,
		QRCode:           p.QRCode,
		QRCodeBase64:     p.QRCodeBase64,
		ExpiresAt:        p.ExpiresAt,
		CreatedAt:        &p.CreatedAt,
		Items:            toItems(items),
	}
}

func toItems(items []models.PurchaseItem) []models.PurchaseItemView {
	out := make([]models.PurchaseItemView, 0, len(items))
	for _, item := range items {
		out = append(out, models.PurchaseItemView{
			ItemType:       item.ItemType,
			ItemID:         item.ItemID,
			Quantity:       item.Quantity,
			UnitPriceCents: item.UnitPriceCents,
		})
	}
	return out
}
