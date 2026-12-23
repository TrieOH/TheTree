// Package notify defines the JSON payloads published on the Postgres
// LISTEN/NOTIFY channel (univents_changes) and consumed by the WS hub and
// storefront SSE relay.
package notify

import (
	"encoding/json"
	"uuid"
)

// Channel is the Postgres LISTEN/NOTIFY channel the store publishes on. The WS
// hub routes kind="purchase" events and the SSE relay routes kind="stock"
// deltas.
const Channel = "univents_changes"

const (
	KindStock    = "stock"
	KindPurchase = "purchase"
)

// StockNotification carries changed item IDs (never stock counts): the SSE
// relay re-queries availability from the DB, so a missed notification is a
// stale snapshot rather than data loss. ItemIDs are untagged UUIDs spanning
// ticket_types, product_variants, and program_occurrences.
type StockNotification struct {
	Kind      string      `json:"kind"`
	EditionID uuid.UUID   `json:"edition_id"`
	ItemIDs   []uuid.UUID `json:"item_ids"`
}

// PurchaseNotification is the purchase-event payload. The WS hub maps status
// to the frame type: approved → purchase.confirmed, expired →
// purchase.expired, cancelled → purchase.cancelled.
type PurchaseNotification struct {
	Kind       string    `json:"kind"`
	EditionID  uuid.UUID `json:"edition_id"`
	PurchaseID uuid.UUID `json:"purchase_id"`
	Status     string    `json:"status"`
}

// Parse decodes a channel payload into its kind-specific struct. Returns
// ("", nil, nil) on malformed JSON and (kind, nil, nil) for unknown kinds.
func Parse(payload string) (kind string, stock *StockNotification, purchase *PurchaseNotification) {
	raw := struct {
		Kind string `json:"kind"`
	}{}
	err := json.Unmarshal([]byte(payload), &raw)
	if err != nil {
		return "", nil, nil
	}
	switch raw.Kind {
	case KindStock:
		var n StockNotification
		err = json.Unmarshal([]byte(payload), &n)
		if err != nil {
			return "", nil, nil
		}
		return KindStock, &n, nil
	case KindPurchase:
		var n PurchaseNotification
		err = json.Unmarshal([]byte(payload), &n)
		if err != nil {
			return "", nil, nil
		}
		return KindPurchase, nil, &n
	default:
		return raw.Kind, nil, nil
	}
}
