// Package audit_log is the audit log feature: its repo, handlers and the
// four views over the log. Build wires it. Entries are written through
// internal/audit, never from here.
package audit_log

import (
	"context"
	"time"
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

var (
	_ ports.AuditWriter    = (*Repo)(nil)
	_ ports.AuditReader    = (*Repo)(nil)
	_ ports.AuditRetention = (*Repo)(nil)
)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrAuditEntryNotFound)}
}

// db is the queries handle, on the context's transaction when it carries one.
func (r *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, r.q) }

func mapEntry(src sqlc.AuditLog) models.AuditEntry {
	return models.AuditEntry{
		ID:             src.ID,
		OccurredAt:     src.OccurredAt,
		Action:         models.AuditAction(src.Action),
		Important:      src.Important,
		Outcome:        models.AuditOutcome(src.Outcome),
		ActorKind:      models.AuditActorKind(src.ActorKind),
		ActorID:        src.ActorID,
		APIKeyID:       src.ApiKeyID,
		TargetType:     models.AuditTargetType(src.TargetType),
		TargetID:       src.TargetID,
		ProjectID:      src.ProjectID,
		OrganizationID: src.OrganizationID,
		IP:             src.Ip,
		UserAgent:      src.UserAgent,
		Before:         src.Before,
		After:          src.After,
	}
}

func (r *Repo) Append(ctx context.Context, e models.AuditEntry) error {
	return r.dbe(r.db(ctx).InsertAuditEntry(ctx, sqlc.InsertAuditEntryParams{
		ID:             e.ID,
		OccurredAt:     e.OccurredAt,
		Action:         string(e.Action),
		Important:      e.Important,
		Outcome:        string(e.Outcome),
		ActorKind:      string(e.ActorKind),
		ActorID:        e.ActorID,
		ApiKeyID:       e.APIKeyID,
		TargetType:     string(e.TargetType),
		TargetID:       e.TargetID,
		ProjectID:      e.ProjectID,
		OrganizationID: e.OrganizationID,
		Ip:             e.IP,
		UserAgent:      e.UserAgent,
		Before:         e.Before,
		After:          e.After,
	}))
}

func (r *Repo) ListPlatform(ctx context.Context, in models.ListPlatformAuditLogInput, limit int) ([]models.AuditEntry, error) {
	rows, err := r.db(ctx).ListPlatformAuditEntries(ctx, sqlc.ListPlatformAuditEntriesParams{
		IncludeRoutine: in.IncludeRoutine != nil && *in.IncludeRoutine,
		ProjectID:      in.ProjectID,
		OrganizationID: in.OrganizationID,
		UserID:         in.UserID,
		Cursor:         in.Cursor,
		Action:         (*string)(in.Action),
		ActorID:        in.ActorID,
		TargetID:       in.TargetID,
		Since:          in.Since,
		Until:          in.Until,
		Lim:            limit,
	})
	return database.Many(rows, err, r.dbe, mapEntry)
}

func (r *Repo) ListOrganization(ctx context.Context, organizationID uuid.UUID, f models.AuditFilter, limit int) ([]models.AuditEntry, error) {
	rows, err := r.db(ctx).ListOrganizationAuditEntries(ctx, sqlc.ListOrganizationAuditEntriesParams{
		OrganizationID: organizationID,
		Cursor:         f.Cursor,
		Action:         (*string)(f.Action),
		ActorID:        f.ActorID,
		TargetID:       f.TargetID,
		Since:          f.Since,
		Until:          f.Until,
		Lim:            limit,
	})
	return database.Many(rows, err, r.dbe, mapEntry)
}

func (r *Repo) ListProject(ctx context.Context, projectID uuid.UUID, f models.AuditFilter, limit int) ([]models.AuditEntry, error) {
	rows, err := r.db(ctx).ListProjectAuditEntries(ctx, sqlc.ListProjectAuditEntriesParams{
		ProjectID: projectID,
		Cursor:    f.Cursor,
		Action:    (*string)(f.Action),
		ActorID:   f.ActorID,
		TargetID:  f.TargetID,
		Since:     f.Since,
		Until:     f.Until,
		Lim:       limit,
	})
	return database.Many(rows, err, r.dbe, mapEntry)
}

func (r *Repo) ListUser(ctx context.Context, userID uuid.UUID, f models.AuditFilter, limit int) ([]models.AuditEntry, error) {
	rows, err := r.db(ctx).ListUserAuditEntries(ctx, sqlc.ListUserAuditEntriesParams{
		UserID:   userID,
		Cursor:   f.Cursor,
		Action:   (*string)(f.Action),
		ActorID:  f.ActorID,
		TargetID: f.TargetID,
		Since:    f.Since,
		Until:    f.Until,
		Lim:      limit,
	})
	return database.Many(rows, err, r.dbe, mapEntry)
}

func (r *Repo) ExportUser(ctx context.Context, userID uuid.UUID) ([]models.AuditEntry, error) {
	rows, err := r.db(ctx).ExportUserAuditEntries(ctx, userID)
	return database.Many(rows, err, r.dbe, mapEntry)
}

func (r *Repo) DeleteExpired(ctx context.Context, routineBefore, importantBefore time.Time) (int64, error) {
	n, err := r.db(ctx).DeleteExpiredAuditEntries(ctx, sqlc.DeleteExpiredAuditEntriesParams{
		RoutineBefore:   routineBefore,
		ImportantBefore: importantBefore,
	})
	if err != nil {
		return 0, r.dbe(err)
	}
	return n, nil
}
