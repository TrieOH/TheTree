package webhook_events

import (
	"context"
	"uuid"

	"payssage/gen/db"
	"payssage/internal/rules/authz"
	"payssage/models"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) GetWebhookEvent(ctx context.Context, eventID uuid.UUID) (*models.WebhookEvent, error) {
	event, err := o.DB.GetWebhookEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, event.WalletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return event, nil
}

func (o *Operations) ListWebhookEvents(ctx context.Context, walletID uuid.UUID, eventType *string, cursor *uuid.UUID, limit *int) (*models.EventPage, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return models.NewPage(limit, func(e *models.WebhookEvent) uuid.UUID { return e.ID }, func(limit int) ([]models.WebhookEvent, error) {
		return o.DB.ListWebhookEventsByWallet(ctx, db.ListWebhookEventsByWalletParams{WalletID: walletID, EventType: eventType, Cursor: cursor, MaxRows: limit})
	})
}
