package payssage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"uuid"
)

// maxWebhookBody bounds what ParseWebhook reads.
const maxWebhookBody = 1 << 20

// ErrWebhookSignature is a webhook that Payssage didn't sign with this
// secret: answer 401 and ignore it.
var ErrWebhookSignature = errors.New("payssage: webhook signature doesn't match")

// Event types. A payment event is "payment." and the IntentStatus.
const (
	EventRefundSucceeded    = "refund.succeeded"
	EventRefundFailed       = "refund.failed"
	EventDisputeOpened      = "dispute.opened"
	EventDisputeWon         = "dispute.won"
	EventDisputeLost        = "dispute.lost"
	EventSellerConnected    = "seller.connected"
	EventSellerDisconnected = "seller.disconnected"
	EventTest               = "test"
)

// Event is a webhook from Payssage.
type Event struct {
	// ID is the same every time the event is sent, so repeats can be skipped.
	ID       uuid.UUID `json:"event_id"`
	Type     string    `json:"event_type"`
	WalletID uuid.UUID `json:"wallet_id"`
	// IntentID and OrderID are the payment, by Payssage's ID and by yours.
	// Both are nil when the event is about a seller.
	IntentID *uuid.UUID `json:"intent_id"`
	OrderID  *string    `json:"order_id"`
	GroupID  *string    `json:"group_id"`
	// Sandbox is a payment where no money moved. Always check it: don't hand
	// anything out for one.
	Sandbox bool `json:"sandbox"`
	// Late is a payment that got through after its deadline. Keep it or
	// refund it.
	Late         bool            `json:"late"`
	Provider     string          `json:"provider"`
	StatusDetail *string         `json:"status_detail"`
	Payload      json.RawMessage `json:"payload"`
}

// PaymentStatus is the payment's new status, on a payment event.
func (e *Event) PaymentStatus() (IntentStatus, bool) {
	status, ok := strings.CutPrefix(e.Type, "payment.")
	return IntentStatus(status), ok
}

// Refund is the refund of a refund event.
func (e *Event) Refund() (*Refund, error) { return payload[Refund](e, "refund.") }

// Dispute is the dispute of a dispute event.
func (e *Event) Dispute() (*Dispute, error) { return payload[Dispute](e, "dispute.") }

// Seller is the seller of a seller event, with your own reference.
func (e *Event) Seller() (*ConnectedSeller, error) { return payload[ConnectedSeller](e, "seller.") }

func payload[T any](e *Event, prefix string) (*T, error) {
	if !strings.HasPrefix(e.Type, prefix) {
		return nil, fmt.Errorf("payssage: a %s event has no %sdata", e.Type, prefix)
	}
	var out T
	err := json.Unmarshal(e.Payload, &out)
	if err != nil {
		return nil, fmt.Errorf("payssage: decode %s payload: %w", e.Type, err)
	}
	return &out, nil
}

// ParseWebhook checks that Payssage signed the request with the endpoint's
// secret, and reads its event.
func ParseWebhook(r *http.Request, secret string) (*Event, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody))
	if err != nil {
		return nil, fmt.Errorf("payssage: read webhook: %w", err)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if secret == "" || !hmac.Equal([]byte(r.Header.Get("X-Payssage-Signature")), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		return nil, ErrWebhookSignature
	}
	var event Event
	err = json.Unmarshal(body, &event)
	if err != nil {
		return nil, fmt.Errorf("payssage: decode webhook: %w", err)
	}
	return &event, nil
}

// SeenEvents remembers which events were handled, so repeats are skipped. Keep
// it in your database: a unique column with the event's ID is enough.
type SeenEvents interface {
	Seen(ctx context.Context, eventID uuid.UUID) (bool, error)
	MarkSeen(ctx context.Context, eventID uuid.UUID) error
}

// WebhookHandler serves an endpoint: it checks the signature, skips repeats,
// and calls handle with each event. An error makes Payssage send the event
// again later, so handle must be fine with running twice for the same one.
func WebhookHandler(secret string, seen SeenEvents, handle func(ctx context.Context, event *Event) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event, err := ParseWebhook(r, secret)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, ErrWebhookSignature) {
				status = http.StatusUnauthorized
			}
			w.WriteHeader(status)
			return
		}
		repeat, err := seen.Seen(r.Context(), event.ID)
		if err == nil && !repeat {
			err = handle(r.Context(), event)
			if err == nil {
				err = seen.MarkSeen(r.Context(), event.ID)
			}
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
