package ws_tokens

import (
	"context"
	"errors"
	"univents/errs"
	"univents/internal/sqlc"
	"univents/models"
	"univents/ports"

	"github.com/TrieOH/ts/kit/database"

	"github.com/jackc/pgx/v5"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.WsTokenRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrWSTokenNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapWsToken(src sqlc.WsToken) models.WsToken {
	return models.WsToken{
		ID:         src.ID,
		PurchaseID: src.PurchaseID,
		UserID:     src.UserID,
		TokenHash:  src.TokenHash,
		ExpiresAt:  src.ExpiresAt,
		UsedAt:     src.UsedAt,
	}
}

func (repo *Repo) Create(ctx context.Context, toCreate *models.WsToken) (*models.WsToken, error) {
	result, err := repo.db(ctx).CreateWsToken(ctx, sqlc.CreateWsTokenParams{
		PurchaseID: toCreate.PurchaseID,
		UserID:     toCreate.UserID,
		TokenHash:  toCreate.TokenHash,
		ExpiresAt:  toCreate.ExpiresAt,
	})
	return database.One(result, err, repo.dbe, mapWsToken)
}

// Consume atomically marks an unused, unexpired token as used, returning (nil, nil) if missing, used, or expired.
func (repo *Repo) Consume(ctx context.Context, tokenHash string) (*models.WsToken, error) {
	result, err := repo.db(ctx).ConsumeWsToken(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			//nolint:nilnil // guard missed — missing/already-used/expired; the handshake rejects
			return nil, nil
		}
		return nil, repo.dbe(err)
	}
	return new(mapWsToken(result)), nil
}
