package notifications

import (
	"context"
	"encoding/json"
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

var _ ports.NotificationRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrNotificationNotFound)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapNotification(src sqlc.Notification) models.Notification {
	n := models.Notification{
		ID: src.ID, ActorID: src.ActorID, Kind: models.NotificationKind(src.Kind), ReferenceID: src.ReferenceID,
		Occasion: src.Occasion, ReadAt: src.ReadAt, CreatedAt: src.CreatedAt,
	}
	_ = json.Unmarshal(src.Details, &n.Details)
	return n
}

func (repo *Repo) Create(ctx context.Context, n models.Notification) (*models.Notification, error) {
	details, err := json.Marshal(n.Details)
	if err != nil {
		return nil, err
	}
	row, err := repo.db(ctx).CreateNotification(ctx, sqlc.CreateNotificationParams{
		ActorID: n.ActorID, Kind: string(n.Kind), ReferenceID: n.ReferenceID, Details: details, Occasion: n.Occasion,
	})
	return database.One(row, err, repo.dbe, mapNotification)
}

func (repo *Repo) Get(ctx context.Context, id uuid.UUID) (*models.Notification, error) {
	row, err := repo.db(ctx).GetNotification(ctx, id)
	return database.One(row, err, repo.dbe, mapNotification)
}

func (repo *Repo) List(ctx context.Context, actorID uuid.UUID, unreadOnly bool, cursor *uuid.UUID, limit int) ([]models.Notification, error) {
	rows, err := repo.db(ctx).ListNotifications(ctx, sqlc.ListNotificationsParams{
		ActorID: actorID, UnreadOnly: unreadOnly, Cursor: cursor, MaxRows: limit,
	})
	return database.Many(rows, err, repo.dbe, mapNotification)
}

func (repo *Repo) CountUnread(ctx context.Context, actorID uuid.UUID) (int64, error) {
	n, err := repo.db(ctx).CountUnreadNotifications(ctx, actorID)
	return n, repo.dbe(err)
}

func (repo *Repo) Read(ctx context.Context, actorID uuid.UUID, id *uuid.UUID) (int64, error) {
	n, err := repo.db(ctx).ReadNotifications(ctx, sqlc.ReadNotificationsParams{ActorID: actorID, ID: id})
	return n, repo.dbe(err)
}

func (repo *Repo) ListWalletNotified(ctx context.Context, walletID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).ListWalletNotified(ctx, walletID)
	return ids, repo.dbe(err)
}

func (repo *Repo) RefundRate(ctx context.Context, intentID uuid.UUID) (*models.RefundRate, error) {
	row, err := repo.db(ctx).SellerRefundRate(ctx, intentID)
	return database.One(row, err, repo.dbe, func(src sqlc.SellerRefundRateRow) models.RefundRate {
		return models.RefundRate{SellerID: src.SellerID, Paid: src.Paid, Refunded: src.Refunded}
	})
}
