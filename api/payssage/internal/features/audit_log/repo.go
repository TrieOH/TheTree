package audit_log

import (
	"context"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.AuditRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(database.ErrNotFound)}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func (repo *Repo) Append(ctx context.Context, e models.AuditEntry) error {
	return repo.dbe(repo.db(ctx).AppendAuditEntry(ctx, sqlc.AppendAuditEntryParams{
		ID: e.ID, OccurredAt: e.OccurredAt, Action: string(e.Action), Important: e.Important, Failed: e.Failed,
		ActorKind: string(e.ActorKind), ActorID: e.ActorID, KeyName: e.KeyName, ClaimedUser: e.ClaimedUser, Ip: e.IP,
		TargetID: e.TargetID, WalletID: e.WalletID, OrganizationID: e.OrganizationID, Before: e.Before, After: e.After,
	}))
}

func (repo *Repo) List(ctx context.Context, scope models.AuditScope, f models.AuditFilter, limit int) ([]models.AuditEntry, error) {
	rows, err := repo.db(ctx).ListAuditEntries(ctx, sqlc.ListAuditEntriesParams{
		WalletID: scope.WalletID, OrganizationID: scope.OrganizationID, ActorID: scope.ActorID,
		Action: f.Action, TargetID: f.TargetID, Since: f.Since, Until: f.Until, Cursor: f.Cursor, MaxRows: limit,
	})
	return database.Many(rows, err, repo.dbe, func(src sqlc.AuditLog) models.AuditEntry {
		return models.AuditEntry{
			ID: src.ID, OccurredAt: src.OccurredAt, Action: models.AuditAction(src.Action), Important: src.Important, Failed: src.Failed,
			ActorKind: models.AuditActorKind(src.ActorKind), ActorID: src.ActorID, KeyName: src.KeyName, ClaimedUser: src.ClaimedUser, IP: src.Ip,
			TargetID: src.TargetID, WalletID: src.WalletID, OrganizationID: src.OrganizationID, Before: src.Before, After: src.After,
		}
	})
}

func (repo *Repo) DeleteExpired(ctx context.Context) error {
	return repo.dbe(repo.db(ctx).DeleteExpiredAuditEntries(ctx))
}
