package informd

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
	"time"
	"uuid"
)

// maxWebhookBody bounds what ParseWebhook reads.
const maxWebhookBody = 1 << 20

// ErrWebhookSignature is a webhook that Informd didn't sign with this
// secret: answer 401 and ignore it.
var ErrWebhookSignature = errors.New("informd: webhook signature doesn't match")

// Event types.
const (
	EventResponseSent      = "response.sent"
	EventResponseEdited    = "response.edited"
	EventResponseCorrected = "response.corrected"
	EventResponseDeleted   = "response.deleted"
	EventFormPublished     = "form.published"
	EventFormOpened        = "form.opened"
	EventFormClosed        = "form.closed"
	EventFormDeleted       = "form.deleted"
	EventFormRestored      = "form.restored"
	EventTest              = "test"
)

// Event is a webhook from Informd. It has IDs and never an answer: ask for the
// rest with GetResponse.
type Event struct {
	// ID is the same every time the event is sent, so repeats can be skipped.
	ID         uuid.UUID `json:"event_id"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurred_at"`
	// FormID and the place it's in are nil only in a test.
	FormID         *uuid.UUID `json:"form_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	// ResponseID and SessionID are nil when the event isn't about a response,
	// and when the form is anonymous.
	ResponseID *uuid.UUID `json:"response_id"`
	SessionID  *uuid.UUID `json:"session_id"`
}

// ParseWebhook checks that Informd signed the request with the webhook's
// secret, and reads its event.
func ParseWebhook(r *http.Request, secret string) (*Event, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody))
	if err != nil {
		return nil, fmt.Errorf("informd: read webhook: %w", err)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if secret == "" || !hmac.Equal([]byte(r.Header.Get("X-Informd-Signature")), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		return nil, ErrWebhookSignature
	}
	var event Event
	err = json.Unmarshal(body, &event)
	if err != nil {
		return nil, fmt.Errorf("informd: decode webhook: %w", err)
	}
	return &event, nil
}

// SeenEvents remembers which events were handled, so repeats are skipped. Keep
// it in your database: a unique column with the event's ID is enough.
type SeenEvents interface {
	Seen(ctx context.Context, eventID uuid.UUID) (bool, error)
	MarkSeen(ctx context.Context, eventID uuid.UUID) error
}

// WebhookHandler serves a webhook: it checks the signature, skips repeats,
// and calls handle with each event. An error makes Informd send the event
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
