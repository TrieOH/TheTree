// Package notify defines the JSON payloads published on the Postgres
// LISTEN/NOTIFY channel (univents_changes) and consumed by the WS hub and
// storefront SSE relay.
package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"uuid"

	"univents/models"

	"github.com/TrieOH/ts/kit/telemetry"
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

// Notifier publishes to a Postgres LISTEN/NOTIFY channel.
type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

// Publisher tells the WS hub and the SSE relay what changed. It is best
// effort: a failure is logged, and never fails what changed.
type Publisher struct{ Notifier }

// Stock says these items' stock changed, so the relay re-queries it.
func (p Publisher) Stock(ctx context.Context, editionID uuid.UUID, itemIDs ...uuid.UUID) {
	p.publish(ctx, StockNotification{Kind: KindStock, EditionID: editionID, ItemIDs: itemIDs})
}

// Purchase says a purchase reached its status.
func (p Publisher) Purchase(ctx context.Context, purchase *models.Purchase) {
	p.publish(ctx, PurchaseNotification{Kind: KindPurchase, EditionID: purchase.EditionID, PurchaseID: purchase.ID, Status: string(purchase.Status)})
}

func (p Publisher) publish(ctx context.Context, payload any) {
	raw, err := json.Marshal(payload)
	if err == nil {
		err = p.Notify(ctx, Channel, string(raw))
	}
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to publish a change",
			slog.String("channel", Channel),
			slog.String("payload", string(raw)),
			telemetry.Err(err))
	}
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
