package blacklist

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"errors"

	"github.com/TrieOH/ts/kit/database"

	"github.com/jackc/pgx/v5"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.BlacklistRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrBlacklistEntryNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapEntry(src sqlc.BlacklistEntry) models.BlacklistEntry {
	return models.BlacklistEntry{
		ID:               src.ID,
		CreatedByActorID: src.CreatedByActorID,
		ProjectID:        src.ProjectID,
		Type:             models.BlacklistEntryType(src.Type),
		Target:           src.Target,
		Reason:           src.Reason,
		Metadata:         src.Metadata,
		CreatedAt:        src.CreatedAt,
		ExpiresAt:        src.ExpiresAt,
	}
}

func (repo *Repo) Append(ctx context.Context, entry models.BlacklistEntry) (bool, error) {
	_, err := repo.db(ctx).AppendBlacklistEntry(ctx, sqlc.AppendBlacklistEntryParams{
		CreatedByActorID: entry.CreatedByActorID,
		ProjectID:        entry.ProjectID,
		Type:             string(entry.Type),
		Target:           entry.Target,
		Reason:           entry.Reason,
		Metadata:         entry.Metadata,
		ExpiresAt:        entry.ExpiresAt,
	})
	// ON CONFLICT DO NOTHING returns no row when the entry is already there.
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, repo.dbe(err)
	}
	return true, nil
}

func (repo *Repo) Put(ctx context.Context, entry models.BlacklistEntry) error {
	err := repo.db(ctx).PutBlacklistEntry(ctx, sqlc.PutBlacklistEntryParams{
		CreatedByActorID: entry.CreatedByActorID,
		ProjectID:        entry.ProjectID,
		Type:             string(entry.Type),
		Target:           entry.Target,
		Reason:           entry.Reason,
		Metadata:         entry.Metadata,
		ExpiresAt:        entry.ExpiresAt,
	})
	if err != nil {
		return repo.dbe(err)
	}
	return nil
}

func (repo *Repo) GetByTarget(ctx context.Context, target string) (*models.BlacklistEntry, error) {
	sqlcEntry, err := repo.db(ctx).GetBlacklistEntryByTarget(ctx, target)
	return database.One(sqlcEntry, err, repo.dbe, mapEntry)
}

func (repo *Repo) GetByTargetAndType(ctx context.Context, target string, entryType models.BlacklistEntryType) (*models.BlacklistEntry, error) {
	sqlcEntry, err := repo.db(ctx).GetBlacklistEntryByTargetAndType(ctx, sqlc.GetBlacklistEntryByTargetAndTypeParams{
		Target: target,
		Type:   string(entryType),
	})
	return database.One(sqlcEntry, err, repo.dbe, mapEntry)
}

func (repo *Repo) ListActiveForVerify(ctx context.Context, tokenTargets []string, actorTarget string) ([]models.BlacklistEntry, error) {
	targets := make([]string, 0, len(tokenTargets)+1)
	targets = append(targets, tokenTargets...)
	targets = append(targets, actorTarget)
	sqlcEntries, err := repo.db(ctx).ListActiveBlacklistEntriesForVerify(ctx, targets)
	return database.Many(sqlcEntries, err, repo.dbe, mapEntry)
}
