package models

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/types"
)

// @ Where your app hears of what happens to the forms of an organization, a
// @ namespace or a group.
type Webhook struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	Name           string     `json:"name"`
	URL            string     `json:"url"`
	// @ The events it gets. Empty for all of them.
	EventTypes []string `json:"event_types"`
	// @ While it's paused, events wait for up to 30 days.
	Paused        bool `json:"paused"`
	SecretVersion int  `json:"-"`
	// @ What signs every delivery. `X-Informd-Signature` is the HMAC-SHA256 of
	// @ the body with it, in hex: check it before you believe one.
	Secret    string    `db:",optional"    json:"secret"`
	CreatedAt time.Time `json:"created_at"`
}

// Place is where it belongs.
func (w *Webhook) Place() Place {
	return Place{OrganizationID: w.OrganizationID, NamespaceID: w.NamespaceID, GroupID: w.GroupID}
}

// @ The body of the creation of a webhook.
type CreateWebhookInput struct {
	Name string    `json:"name" validate:"required,max=100"  example:"Univents"`
	URL  types.URL `json:"url"  validate:"required,max=2000" example:"https://example.com/webhooks/informd"`
	// @ Like `response.sent`, or `response.*` for all about responses. Left
	// @ out, all events.
	EventTypes []string `json:"event_types" validate:"max=20" example:"[\"response.*\"]"`
}

// @ The body of updateWebhook. What is left out stays as it is.
type UpdateWebhookInput struct {
	Name       *string    `json:"name"        validate:"omitempty,min=1,max=100"`
	URL        *types.URL `json:"url"         validate:"omitempty,max=2000"`
	EventTypes *[]string  `json:"event_types" validate:"omitempty,max=20"`
	Paused     *bool      `json:"paused"`
}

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
	// EventTest is one someone sends to try a webhook.
	EventTest = "test"
)

var eventTypes = []string{
	EventResponseSent, EventResponseEdited, EventResponseCorrected, EventResponseDeleted, "response.*",
	EventFormPublished, EventFormOpened, EventFormClosed, EventFormDeleted, EventFormRestored, "form.*",
}

// UnknownEvents are what is wrong with the events someone asked for.
func UnknownEvents(asked []string) (problems []fielderr.Field) {
	for i, event := range asked {
		if !slices.Contains(eventTypes, event) {
			problems = append(problems, fielderr.Field{Field: fmt.Sprintf("event_types[%d]", i), Message: "use one of: " + strings.Join(eventTypes, ", ")})
		}
	}
	return problems
}

// @ What a webhook gets. It has IDs and never an answer: ask Informd for the
// @ rest with your app key.
type WebhookEvent struct {
	// @ The same on every try and for every webhook, so you can skip repeats.
	EventID    uuid.UUID `json:"event_id"`
	Type       string    `json:"type"        example:"response.sent"`
	OccurredAt time.Time `json:"occurred_at"`
	// @ Null only in a test.
	FormID         *uuid.UUID `json:"form_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	// @ Null when it isn't about a response, or when the form is anonymous.
	ResponseID *uuid.UUID `json:"response_id"`
	// @ The form session it was sent with. Null without one, or when the form is
	// @ anonymous.
	SessionID *uuid.UUID `json:"session_id"`
}

type DeliveryStatus string

const (
	DeliveryPending   DeliveryStatus = "pending"
	DeliveryDelivered DeliveryStatus = "delivered"
	DeliveryFailed    DeliveryStatus = "failed"
)

// @ One event on its way to one webhook. It's tried 10 times over a few hours,
// @ until your app answers with a 2xx, and kept for 30 days.
type WebhookDelivery struct {
	ID        uuid.UUID `json:"id"`
	WebhookID uuid.UUID `json:"webhook_id"`
	EventID   uuid.UUID `json:"event_id"`
	EventType string    `json:"event_type"`
	// @ What is sent, a WebhookEvent.
	Body            json.RawMessage `json:"body"`
	Status          DeliveryStatus  `json:"status"`
	Attempts        int             `json:"attempts"`
	LastAttemptedAt *time.Time      `json:"last_attempted_at"`
	// @ What your app answered the last time. Null if it didn't.
	ResponseStatus *int `json:"response_status"`
	// @ The start of it, or what went wrong.
	ResponseBody *string   `json:"response_body"`
	CreatedAt    time.Time `json:"created_at"`
}

type WebhookDeliveryPage = Page[WebhookDelivery]

// WebhookDeliveryJob is the job that sends one.
type WebhookDeliveryJob struct {
	DeliveryID uuid.UUID `json:"delivery_id"`
}
