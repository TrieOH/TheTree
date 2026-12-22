package moderation

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var (
	_ ports.ModerationRepo   = (*Repo)(nil)
	_ ports.BanChecker       = (*Repo)(nil)
	_ ports.BanIdentityStore = (*Repo)(nil)
)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrBanNotFound)}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapBan(src sqlc.ListActiveBansRow) models.Ban {
	return models.Ban{
		ID: src.ID, Kind: models.BanKind(src.Kind), ProjectID: src.ProjectID, ProjectName: src.ProjectName,
		ActorID: src.ActorID, Email: src.Email, Reason: src.Reason, BannedBy: &src.BannedBy, BannedAt: src.BannedAt,
	}
}

func (repo *Repo) CreateBan(ctx context.Context, ban models.NewBan) (uuid.UUID, error) {
	id, err := repo.db(ctx).CreateBan(ctx, sqlc.CreateBanParams{
		Kind: string(ban.Kind), ProjectID: ban.ProjectID, ActorID: ban.ActorID, Reason: ban.Reason, BannedBy: ban.BannedBy,
	})
	return id, repo.dbe(err)
}

func (repo *Repo) ListBans(ctx context.Context, projectID *uuid.UUID, hash *string) ([]models.Ban, error) {
	rows, err := repo.db(ctx).ListActiveBans(ctx, sqlc.ListActiveBansParams{ProjectID: projectID, Hash: hash})
	return database.Many(rows, err, repo.dbe, mapBan)
}

func (repo *Repo) GetProjectBan(ctx context.Context, projectID uuid.UUID) (*models.Ban, error) {
	row, err := repo.db(ctx).GetActiveProjectBan(ctx, &projectID)
	return database.One(sqlc.ListActiveBansRow(row), err, repo.dbe, mapBan)
}

func (repo *Repo) GetUserBan(ctx context.Context, projectID *uuid.UUID, actorID uuid.UUID) (*models.Ban, error) {
	row, err := repo.db(ctx).GetActiveUserBan(ctx, sqlc.GetActiveUserBanParams{ProjectID: projectID, ActorID: &actorID})
	return database.One(sqlc.ListActiveBansRow(row), err, repo.dbe, mapBan)
}

func (repo *Repo) LiftBan(ctx context.Context, id, by uuid.UUID) (bool, error) {
	n, err := repo.db(ctx).LiftBan(ctx, sqlc.LiftBanParams{ID: id, LiftedBy: &by})
	if err != nil || n == 0 {
		return false, repo.dbe(err)
	}
	return true, repo.dbe(repo.db(ctx).DeleteBanIdentities(ctx, id))
}

// ── who a ban keeps out ───────────────────────────────────────────────────

func (repo *Repo) SessionBlock(ctx context.Context, actorID uuid.UUID) (models.SessionBlock, error) {
	row, err := repo.db(ctx).GetSessionBlock(ctx, actorID)
	if err != nil {
		return models.SessionBlock{}, repo.dbe(err)
	}
	out := models.SessionBlock{ProjectBlocked: row.ProjectBlocked}
	if row.BanReason != nil {
		out.Ban = &models.PersonBan{Reason: *row.BanReason, SupportEmail: row.SupportEmail}
	}
	return out, nil
}

func (repo *Repo) ProjectBlocked(ctx context.Context, projectID uuid.UUID) (bool, error) {
	blocked, err := repo.db(ctx).IsProjectBlocked(ctx, &projectID)
	return blocked, repo.dbe(err)
}

func (repo *Repo) ActorBanned(ctx context.Context, actorID uuid.UUID) (bool, error) {
	banned, err := repo.db(ctx).IsActorBanned(ctx, &actorID)
	return banned, repo.dbe(err)
}

func (repo *Repo) FindIdentityBan(ctx context.Context, projectID *uuid.UUID, hashes []string) (*models.PersonBan, error) {
	row, err := repo.db(ctx).FindIdentityBan(ctx, sqlc.FindIdentityBanParams{ProjectID: projectID, Hashes: hashes})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nobody banned is an answer here
	}
	return database.One(row, err, repo.dbe, func(src sqlc.FindIdentityBanRow) models.PersonBan { return models.PersonBan(src) })
}

func (repo *Repo) KnownEmails(ctx context.Context, actorID uuid.UUID) ([]string, error) {
	list, err := repo.db(ctx).ListActorEmails(ctx, actorID)
	return list, repo.dbe(err)
}

func (repo *Repo) LinkedIdentities(ctx context.Context, actorID uuid.UUID) ([]models.ActorExternalIdentities, error) {
	rows, err := repo.db(ctx).ListExternalIdentitiesByActor(ctx, actorID)
	return database.Many(rows, err, repo.dbe, func(src sqlc.ActorExternalIdentity) models.ActorExternalIdentities {
		return models.ActorExternalIdentities{ActorID: src.ActorID, Provider: models.OAuthProvider(src.Provider), Subject: src.Subject}
	})
}

func (repo *Repo) AddHashes(ctx context.Context, banID, actorID uuid.UUID, hashes []string) error {
	err := repo.db(ctx).AddBanIdentities(ctx, sqlc.AddBanIdentitiesParams{BanID: banID, Hashes: hashes})
	if err != nil {
		return repo.dbe(err)
	}
	return repo.dbe(repo.db(ctx).CopyAcceptanceHashesToBan(ctx, sqlc.CopyAcceptanceHashesToBanParams{BanID: banID, ActorID: actorID}))
}

func (repo *Repo) ActiveUserBans(ctx context.Context, actorIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := repo.db(ctx).ListActiveUserBansOf(ctx, actorIDs)
	if err != nil {
		return nil, repo.dbe(err)
	}
	out := make(map[uuid.UUID]uuid.UUID, len(rows))
	for _, row := range rows {
		out[row.ActorID] = row.ID
	}
	return out, nil
}

// ── warnings ──────────────────────────────────────────────────────────────

func mapWarning(src sqlc.ProjectWarning) models.ProjectWarning {
	return models.ProjectWarning{
		ID: src.ID, ProjectID: src.ProjectID, Reason: src.Reason, Deadline: src.Deadline, WarnedBy: &src.WarnedBy, CreatedAt: src.CreatedAt,
	}
}

func (repo *Repo) CreateWarning(ctx context.Context, w models.ProjectWarning) (*models.ProjectWarning, error) {
	row, err := repo.db(ctx).CreateProjectWarning(ctx, sqlc.CreateProjectWarningParams{
		ProjectID: w.ProjectID, Reason: w.Reason, Deadline: w.Deadline, WarnedBy: *w.WarnedBy,
	})
	return database.One(row, err, repo.dbe, mapWarning)
}

func (repo *Repo) ListWarnings(ctx context.Context, projectID uuid.UUID) ([]models.ProjectWarning, error) {
	rows, err := repo.db(ctx).ListProjectWarnings(ctx, projectID)
	return database.Many(rows, err, repo.dbe, mapWarning)
}

func (repo *Repo) Notify(ctx context.Context, n models.Notification) error {
	_, err := repo.db(ctx).NotifyActiveHuman(ctx, sqlc.NotifyActiveHumanParams{
		ActorID: n.ActorID, Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return repo.dbe(err)
}

// DeleteOld deletes the bans lifted and the warnings given before the time,
// and the hashes no sign-up can meet any more.
func (repo *Repo) DeleteOld(ctx context.Context, before time.Time) (int64, error) {
	_, err := repo.db(ctx).ForgetIdentitiesOfDeletedProjects(ctx)
	if err != nil {
		return 0, repo.dbe(err)
	}
	bans, err := repo.db(ctx).DeleteOldLiftedBans(ctx, before)
	if err != nil {
		return 0, repo.dbe(err)
	}
	warnings, err := repo.db(ctx).DeleteOldProjectWarnings(ctx, before)
	return bans + warnings, repo.dbe(err)
}
