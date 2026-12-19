package notifications

import (
	"context"
	"encoding/json"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.NotificationRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrNotificationNotFound),
	}
}

func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapNotification(src sqlc.Notification) models.Notification {
	return models.Notification{
		ID:          src.ID,
		ActorID:     src.ActorID,
		Kind:        src.Kind,
		Category:    models.NotificationCategory(src.Category),
		Payload:     src.Payload,
		ReferenceID: src.ReferenceID,
		ReadAt:      src.ReadAt,
		CreatedAt:   src.CreatedAt,
	}
}

func (r *Repo) Create(ctx context.Context, n models.Notification) (*models.Notification, error) {
	payload := n.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	category := n.Category
	if category == "" {
		category = models.NotificationCategoryInfo
	}
	row, err := r.db(ctx).CreateNotification(ctx, sqlc.CreateNotificationParams{
		ActorID:     n.ActorID,
		Kind:        n.Kind,
		Category:    string(category),
		Payload:     payload,
		ReferenceID: n.ReferenceID,
	})
	return database.One(row, err, r.dbe, mapNotification)
}

func (r *Repo) ListForActor(ctx context.Context, actorID uuid.UUID, unreadOnly bool, kind *string, limit, offset int) ([]models.Notification, error) {
	rows, err := r.db(ctx).ListNotificationsForActor(ctx, sqlc.ListNotificationsForActorParams{
		ActorID:    actorID,
		UnreadOnly: unreadOnly,
		Kind:       kind,
		Lim:        limit,
		Off:        offset,
	})
	return database.Many(rows, err, r.dbe, mapNotification)
}

func (r *Repo) CountUnreadForActor(ctx context.Context, actorID uuid.UUID) (int, error) {
	count, err := r.db(ctx).CountUnreadNotificationsForActor(ctx, actorID)
	if err != nil {
		return 0, r.dbe(err)
	}
	return count, nil
}

func (r *Repo) MarkRead(ctx context.Context, id, actorID uuid.UUID) (*models.Notification, error) {
	row, err := r.db(ctx).MarkNotificationRead(ctx, sqlc.MarkNotificationReadParams{
		ID:      id,
		ActorID: actorID,
	})
	return database.One(row, err, r.dbe, mapNotification)
}

func (r *Repo) MarkAllRead(ctx context.Context, actorID uuid.UUID) error {
	return r.dbe(r.db(ctx).MarkAllNotificationsRead(ctx, actorID))
}

func (r *Repo) ResolveByReference(ctx context.Context, kind string, referenceID uuid.UUID, status string) error {
	return r.dbe(r.db(ctx).ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
		Status:      status,
		Kind:        kind,
		ReferenceID: &referenceID,
	}))
}

func (r *Repo) ExistsForActorAndReference(ctx context.Context, actorID uuid.UUID, kind string, referenceID uuid.UUID) (bool, error) {
	exists, err := r.db(ctx).NotificationExistsForActorAndReference(ctx, sqlc.NotificationExistsForActorAndReferenceParams{
		ActorID:     actorID,
		Kind:        kind,
		ReferenceID: &referenceID,
	})
	if err != nil {
		return false, r.dbe(err)
	}
	return exists, nil
}
