// Package webhooks tells apps what happened to their forms, and lets a place's
// admins say where to.
package webhooks

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"lib/crypto"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	"github.com/TrieOH/ts/kit/netguard"
	"github.com/TrieOH/ts/kit/validator"
)

// maxWebhooks is how many one place can have.
const maxWebhooks = 10

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	Audit  *audit_log.Log
	Events *Emitter
	// Trusted are the internal addresses a webhook may have anyway.
	Trusted netguard.Trusted
	// Client sends the webhooks, only to addresses it may.
	Client *http.Client
	// Secret is what the secret of each webhook is made from.
	Secret []byte
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) secret(w *models.Webhook) string {
	return crypto.HashHMACSHA256("webhook|"+w.ID.String()+"|"+strconv.Itoa(w.SecretVersion), o.Secret)
}

func (o *Operations) shown(w *models.Webhook, err error) (*models.Webhook, error) {
	if err != nil {
		return nil, err
	}
	w.Secret = o.secret(w)
	return w, nil
}

func (o *Operations) list(ctx context.Context, at models.Place) ([]models.Webhook, error) {
	_, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	webhooks, err := o.DB.ListWebhooksAt(ctx, db.ListWebhooksAtParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID})
	for i := range webhooks {
		webhooks[i].Secret = o.secret(&webhooks[i])
	}
	return webhooks, err
}

func (o *Operations) create(ctx context.Context, at models.Place, body models.CreateWebhookInput) (*models.Webhook, error) {
	before, err := o.list(ctx, at)
	if err != nil {
		return nil, err
	}
	if len(before) >= maxWebhooks {
		return nil, errs.ErrTooManyWebhooks
	}
	err = o.check(string(body.URL), body.EventTypes)
	if err != nil {
		return nil, err
	}
	// The address isn't recorded: some apps put a secret in theirs.
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditWebhookCreated, After: audit_log.Fields{"name": body.Name}}))
	var webhook *models.Webhook
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		webhook, err = o.DB.CreateWebhook(ctx, db.CreateWebhookParams{
			OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID,
			Name: body.Name, Url: string(body.URL), EventTypes: append([]string{}, body.EventTypes...),
		})
		if err != nil {
			return err
		}
		event.Target = &webhook.ID
		return nil
	})
	return o.shown(webhook, err)
}

func (o *Operations) check(url string, eventTypes []string) error {
	problems := models.UnknownEvents(eventTypes)
	if len(problems) > 0 {
		return &validator.Error{Fields: problems}
	}
	if o.Trusted.CheckURL(url) != nil {
		return errs.ErrWebhookURLNotAllowed
	}
	return nil
}

// managed is a webhook of a place the caller is an admin of.
func (o *Operations) managed(ctx context.Context, webhookID uuid.UUID) (*models.Webhook, error) {
	webhook, err := o.DB.GetWebhook(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.At(ctx, webhook.Place(), models.RoleAdmin)
	return webhook, err
}

// save writes a webhook that was changed, and records what isn't its address.
func (o *Operations) save(ctx context.Context, before, after models.Webhook) (*models.Webhook, error) {
	fields := func(w models.Webhook) audit_log.Fields {
		return audit_log.Fields{"name": w.Name, "event_types": w.EventTypes, "paused": w.Paused, "secret_version": w.SecretVersion}
	}
	event := new(audit_log.At(before.Place(), audit_log.Event{Action: models.AuditWebhookChanged, Target: &before.ID, Before: fields(before), After: fields(after)}))
	var saved *models.Webhook
	err := o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) (err error) {
		saved, err = o.DB.SaveWebhook(ctx, db.SaveWebhookParams{
			ID: after.ID, Name: after.Name, Url: after.URL, EventTypes: after.EventTypes, Paused: after.Paused, SecretVersion: after.SecretVersion,
		})
		return err
	})
	return o.shown(saved, err)
}

func (o *Operations) UpdateWebhook(ctx context.Context, webhookID uuid.UUID, body models.UpdateWebhookInput) (*models.Webhook, error) {
	before, err := o.managed(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	after := *before
	if body.Name != nil {
		after.Name = *body.Name
	}
	if body.URL != nil {
		after.URL = string(*body.URL)
	}
	if body.EventTypes != nil {
		after.EventTypes = append([]string{}, *body.EventTypes...)
	}
	if body.Paused != nil {
		after.Paused = *body.Paused
	}
	err = o.check(after.URL, after.EventTypes)
	if err != nil {
		return nil, err
	}
	saved, err := o.save(ctx, *before, after)
	if err != nil || !before.Paused || saved.Paused {
		return saved, err
	}
	return saved, o.unsent(ctx, &webhookID, time.Now()) // what waited for it
}

// RotateWebhookSecret makes a new secret. The old one stops at once.
func (o *Operations) RotateWebhookSecret(ctx context.Context, webhookID uuid.UUID) (*models.Webhook, error) {
	before, err := o.managed(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	after := *before
	after.SecretVersion++
	return o.save(ctx, *before, after)
}

func (o *Operations) DeleteWebhook(ctx context.Context, webhookID uuid.UUID) error {
	webhook, err := o.managed(ctx, webhookID)
	if err != nil {
		return err
	}
	event := new(audit_log.At(webhook.Place(), audit_log.Event{Action: models.AuditWebhookDeleted, Target: &webhookID, Before: audit_log.Fields{"name": webhook.Name}}))
	return o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		return o.DB.DeleteWebhook(ctx, webhookID)
	})
}

// TestWebhook sends a made-up event, also to a paused webhook.
func (o *Operations) TestWebhook(ctx context.Context, webhookID uuid.UUID) (*models.WebhookDelivery, error) {
	_, err := o.managed(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	event := models.WebhookEvent{EventID: uuid.New(), Type: models.EventTest, OccurredAt: time.Now().UTC()}
	body, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	delivery, err := o.DB.CreateDelivery(ctx, db.CreateDeliveryParams{WebhookID: webhookID, EventID: event.EventID, EventType: event.Type, Body: body})
	if err != nil {
		return nil, err
	}
	o.Events.Send(ctx, Outbox{delivery.ID})
	return delivery, nil
}

func (o *Operations) ListWebhookDeliveries(ctx context.Context, webhookID uuid.UUID, status *string, cursor *uuid.UUID, limit *int) (*models.WebhookDeliveryPage, error) {
	_, err := o.managed(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	return models.NewPage(limit, func(d *models.WebhookDelivery) uuid.UUID { return d.ID }, func(limit int) ([]models.WebhookDelivery, error) {
		return o.DB.ListDeliveries(ctx, db.ListDeliveriesParams{WebhookID: webhookID, Status: status, Cursor: cursor, MaxRows: limit})
	})
}

// ResendWebhookDelivery sends one again, delivered before or not. It's the
// same event, so the app can tell.
func (o *Operations) ResendWebhookDelivery(ctx context.Context, webhookID, deliveryID uuid.UUID) (*models.WebhookDelivery, error) {
	_, err := o.managed(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	delivery, err := o.DB.GetDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	if delivery.WebhookID != webhookID {
		return nil, errs.ErrDeliveryNotFound
	}
	delivery, err = o.DB.ResetDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	o.Events.Send(ctx, Outbox{delivery.ID})
	return delivery, nil
}
