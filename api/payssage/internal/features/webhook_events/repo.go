package webhook_events

import (
	"context"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.WebhookEventRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrWebhookEventNotFound),
	}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapWebhookEvent(src sqlc.WebhookEvent) models.WebhookEvent {
	var externalID string
	if src.ExternalID != nil {
		externalID = *src.ExternalID
	}
	return models.WebhookEvent{
		ID:           src.ID,
		WalletID:     src.WalletID,
		IntentID:     src.IntentID,
		Sandbox:      src.Sandbox,
		Provider:     src.Provider,
		ExternalID:   externalID,
		EventType:    src.EventType,
		StatusDetail: src.StatusDetail,
		Payload:      src.Payload,
		ReceivedAt:   src.ReceivedAt,
	}
}

func (r *Repo) Create(ctx context.Context, toCreate models.WebhookEvent) (*models.WebhookEvent, error) {
	row, err := r.db(ctx).CreateWebhookEvent(ctx, sqlc.CreateWebhookEventParams{
		WalletID:     toCreate.WalletID,
		IntentID:     toCreate.IntentID,
		Sandbox:      toCreate.Sandbox,
		Provider:     toCreate.Provider,
		ExternalID:   &toCreate.ExternalID,
		EventType:    toCreate.EventType,
		StatusDetail: toCreate.StatusDetail,
		Payload:      toCreate.Payload,
	})
	return database.One(row, err, r.dbe, mapWebhookEvent)
}

func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.WebhookEvent, error) {
	row, err := r.db(ctx).GetWebhookEventByID(ctx, id)
	return database.One(row, err, r.dbe, mapWebhookEvent)
}

func (r *Repo) ListByWallet(ctx context.Context, walletID uuid.UUID, eventType *string, cursor *uuid.UUID, limit int) ([]models.WebhookEvent, error) {
	rows, err := r.db(ctx).ListWebhookEventsByWallet(ctx, sqlc.ListWebhookEventsByWalletParams{WalletID: walletID, EventType: eventType, Cursor: cursor, MaxRows: limit})
	return database.Many(rows, err, r.dbe, mapWebhookEvent)
}

func (r *Repo) ListByIntent(ctx context.Context, intentID uuid.UUID) ([]models.WebhookEvent, error) {
	rows, err := r.db(ctx).ListWebhookEventsByIntent(ctx, intentID)
	return database.Many(rows, err, r.dbe, mapWebhookEvent)
}

func (r *Repo) DeleteOldMessages(ctx context.Context, limit int) (int64, error) {
	n, err := r.db(ctx).DeleteOldProviderMessages(ctx, limit)
	return n, r.dbe(err)
}
