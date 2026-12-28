// Package purchasing is what checkout, Payssage's webhook, the expiry job and
// the storefront do alike with a purchase and the stock it holds.
package purchasing

import (
	"context"
	"log/slog"
	payssage "sdk/payssage"
	"time"
	"univents/gen/db"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"
)

// Availability is the stock of everything an edition sells or fills
// (available = base - reserved; nil base = unlimited).
func Availability(ctx context.Context, queries *db.DB, editionID uuid.UUID) ([]models.ItemAvailability, error) {
	tickets, err := queries.ListTicketTypeAvailability(ctx, editionID)
	if err != nil {
		return nil, err
	}
	variants, err := queries.ListProductVariantAvailability(ctx, editionID)
	if err != nil {
		return nil, err
	}
	occurrences, err := queries.ListProgramOccurrenceAvailability(ctx, editionID)
	if err != nil {
		return nil, err
	}

	out := make([]models.ItemAvailability, 0, len(tickets)+len(variants)+len(occurrences))
	for _, t := range tickets {
		out = append(out, models.ItemAvailability{ItemType: models.PurchaseItemTypeTicket, ItemID: t.ItemID, BaseQuantity: t.BaseQuantity, ReservedQuantity: t.ReservedQuantity})
	}
	for _, v := range variants {
		out = append(out, models.ItemAvailability{ItemType: models.PurchaseItemTypeProduct, ItemID: v.ItemID, BaseQuantity: v.BaseQuantity, ReservedQuantity: v.ReservedQuantity})
	}
	for _, o := range occurrences {
		out = append(out, models.ItemAvailability{ItemType: models.PurchaseItemTypeProgramOccurrence, ItemID: o.ItemID, BaseQuantity: o.BaseQuantity, ReservedQuantity: o.ReservedQuantity})
	}
	return out, nil
}

// Line is a quantity asked of an item.
type Line struct {
	ItemType models.PurchaseItemType
	ItemID   uuid.UUID
	Quantity int
}

// Lock loads the ticket types and product variants the lines ask for and
// holds their rows until the transaction ends, so whoever buys the same ones
// waits. Everyone locks in the same order, tickets first and then by ID: two
// that locked in different orders could deadlock.
func Lock(ctx context.Context, queries *db.DB, lines []Line) (map[uuid.UUID]models.TicketType, map[uuid.UUID]models.ProductVariant, error) {
	var ticketIDs, variantIDs []uuid.UUID
	for _, line := range lines {
		if line.ItemType == models.PurchaseItemTypeTicket {
			ticketIDs = append(ticketIDs, line.ItemID)
		} else {
			variantIDs = append(variantIDs, line.ItemID)
		}
	}
	tickets := make(map[uuid.UUID]models.TicketType, len(ticketIDs))
	if len(ticketIDs) > 0 {
		locked, err := queries.GetTicketTypesByIDsForUpdate(ctx, ticketIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, t := range locked {
			tickets[t.ID] = t
		}
	}
	variants := make(map[uuid.UUID]models.ProductVariant, len(variantIDs))
	if len(variantIDs) > 0 {
		locked, err := queries.GetProductVariantsByIDsForUpdate(ctx, variantIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, v := range locked {
			variants[v.ID] = v
		}
	}
	return tickets, variants, nil
}

// Short are the items an edition can't give the whole quantity of, in the
// order the lines ask for them. Run it after Lock, or the last unit could be
// sold twice.
func Short(ctx context.Context, queries *db.DB, editionID uuid.UUID, lines []Line) ([]uuid.UUID, error) {
	availability, err := Availability(ctx, queries, editionID)
	if err != nil {
		return nil, err
	}
	stock := make(map[uuid.UUID]models.ItemAvailability, len(availability))
	for _, a := range availability {
		stock[a.ItemID] = a
	}

	requested := make(map[uuid.UUID]int64, len(lines))
	var order []uuid.UUID
	for _, line := range lines {
		if _, ok := requested[line.ItemID]; !ok {
			order = append(order, line.ItemID)
		}
		requested[line.ItemID] += int64(line.Quantity)
	}

	var short []uuid.UUID
	for _, id := range order {
		a, ok := stock[id]
		if !ok || a.BaseQuantity != nil && int64(*a.BaseQuantity)-a.ReservedQuantity < requested[id] {
			short = append(short, id)
		}
	}
	return short, nil
}

// Items are the items of each purchase, by its ID.
func Items(ctx context.Context, queries *db.DB, purchases []models.Purchase) (map[uuid.UUID][]models.PurchaseItem, error) {
	out := make(map[uuid.UUID][]models.PurchaseItem, len(purchases))
	if len(purchases) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(purchases))
	for i, p := range purchases {
		ids[i] = p.ID
	}
	items, err := queries.ListPurchaseItemsByPurchases(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.PurchaseID] = append(out[item.PurchaseID], item)
	}
	return out, nil
}

// ItemIDs are what a purchase bought.
func ItemIDs(items []models.PurchaseItem) []uuid.UUID {
	ids := make([]uuid.UUID, len(items))
	for i, item := range items {
		ids[i] = item.ItemID
	}
	return ids
}

// Move gives the registrations and product purchases of a purchase's items
// the status that goes with the purchase's own, and returns the
// registrations.
func Move(ctx context.Context, queries *db.DB, items []models.PurchaseItem, registration models.RegistrationStatus, product models.ProductPurchaseStatus) ([]models.Registration, error) {
	var registrationIDs, productIDs []uuid.UUID
	for _, item := range items {
		switch {
		case item.RegistrationID != nil && item.ItemType == models.PurchaseItemTypeTicket:
			registrationIDs = append(registrationIDs, *item.RegistrationID)
		case item.ProductPurchaseID != nil && item.ItemType == models.PurchaseItemTypeProduct:
			productIDs = append(productIDs, *item.ProductPurchaseID)
		default:
			telemetry.Log().WarnContext(ctx, "purchase item without the row it bought",
				slog.String("purchase_id", item.PurchaseID.String()),
				slog.String("item_type", string(item.ItemType)))
		}
	}

	var registrations []models.Registration
	if len(registrationIDs) > 0 {
		var err error
		registrations, err = queries.UpdateRegistrationStatuses(ctx, db.UpdateRegistrationStatusesParams{Ids: registrationIDs, Status: registration})
		if err != nil {
			return nil, err
		}
	}
	if len(productIDs) > 0 {
		_, err := queries.UpdateProductPurchaseStatuses(ctx, db.UpdateProductPurchaseStatusesParams{Ids: productIDs, Status: product})
		if err != nil {
			return nil, err
		}
	}
	return registrations, nil
}

// View is a purchase as the API shows it.
func View(p *models.Purchase, items []models.PurchaseItem) models.PurchaseView {
	return models.PurchaseView{
		PurchaseID:       p.ID,
		EditionID:        p.EditionID,
		Status:           p.Status,
		StatusReason:     p.StatusReason,
		TotalCents:       p.TotalCents,
		Currency:         p.Currency,
		PaymentMethod:    p.PaymentMethod,
		PayssageIntentID: p.PayssageIntentID,
		PayerEmail:       p.PayerEmail,
		QRCode:           p.QRCode,
		QRCodeBase64:     p.QRCodeBase64,
		ExpiresAt:        p.ExpiresAt,
		CreatedAt:        &p.CreatedAt,
		Items:            ItemViews(items),
	}
}

func ItemViews(items []models.PurchaseItem) []models.PurchaseItemView {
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

// IntentClient reads Payssage's intents.
type IntentClient interface {
	GetIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

// intentAttempts and intentRetryDelay are how long IntentStatus tries before
// it gives up: a Payssage blip must not fail a read whose truth is the
// purchases table.
const (
	intentAttempts   = 3
	intentRetryDelay = 250 * time.Millisecond
)

// IntentStatus is the status of a pending purchase's Payssage intent. It is
// nil when there is none to ask about, or when Payssage doesn't answer.
func IntentStatus(ctx context.Context, intents IntentClient, purchase *models.Purchase) *string {
	if purchase.Status != models.PurchaseStatusPending || purchase.PayssageIntentID == nil {
		return nil
	}
	id := *purchase.PayssageIntentID
	for attempt := 1; ; attempt++ {
		intent, err := intents.GetIntent(ctx, id)
		if err == nil {
			return new(string(intent.Status))
		}
		if attempt == intentAttempts {
			telemetry.Log().ErrorContext(ctx, "intent status unavailable after retries — degrading (purchases table remains the source of truth)",
				slog.String("intent_id", id.String()),
				slog.Int("attempts", attempt),
				telemetry.Err(err))
			return nil
		}
		select {
		case <-ctx.Done():
			telemetry.Log().WarnContext(ctx, "intent status fetch cancelled",
				slog.String("intent_id", id.String()),
				telemetry.Err(ctx.Err()))
			return nil
		case <-time.After(intentRetryDelay):
		}
	}
}
