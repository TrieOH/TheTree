package models

import (
	"encoding/json"
	"uuid"
)

// ChangesChannel is the Postgres LISTEN/NOTIFY channel that says what changed.
// The WS hub listens for purchases, and the SSE relay for stock.
const ChangesChannel = "univents_changes"

const (
	ChangeStock    = "stock"
	ChangePurchase = "purchase"
)

// StockChange carries changed item IDs (never stock counts): the SSE
// relay re-queries availability from the DB, so a missed notification is a
// stale snapshot rather than data loss. ItemIDs are untagged UUIDs spanning
// ticket_types, product_variants, and program_occurrences.
type StockChange struct {
	Kind      string      `json:"kind"`
	EditionID uuid.UUID   `json:"edition_id"`
	ItemIDs   []uuid.UUID `json:"item_ids"`
}

// StockChanged says these items' stock changed, so the relay re-queries it.
func StockChanged(editionID uuid.UUID, itemIDs ...uuid.UUID) StockChange {
	return StockChange{Kind: ChangeStock, EditionID: editionID, ItemIDs: itemIDs}
}

// PurchaseChange is a purchase that reached a status. The WS hub maps status
// to the frame type: approved → purchase.confirmed, expired →
// purchase.expired, cancelled → purchase.cancelled.
type PurchaseChange struct {
	Kind       string    `json:"kind"`
	EditionID  uuid.UUID `json:"edition_id"`
	PurchaseID uuid.UUID `json:"purchase_id"`
	Status     string    `json:"status"`
}

func PurchaseChanged(p *Purchase) PurchaseChange {
	return PurchaseChange{Kind: ChangePurchase, EditionID: p.EditionID, PurchaseID: p.ID, Status: string(p.Status)}
}

// ParseChange decodes a payload of ChangesChannel: one of the two, or neither
// when it's something else.
func ParseChange(payload string) (stock *StockChange, purchase *PurchaseChange) {
	var kind struct {
		Kind string `json:"kind"`
	}
	raw := []byte(payload)
	if json.Unmarshal(raw, &kind) != nil {
		return nil, nil
	}
	switch kind.Kind {
	case ChangeStock:
		if json.Unmarshal(raw, &stock) == nil {
			return stock, nil
		}
	case ChangePurchase:
		if json.Unmarshal(raw, &purchase) == nil {
			return nil, purchase
		}
	}
	return nil, nil
}
