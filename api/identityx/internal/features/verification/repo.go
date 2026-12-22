package verification

import (
	"context"
	"errors"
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

var _ ports.VerificationRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrProjectNotFound)}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func (repo *Repo) Standing(ctx context.Context, projectID uuid.UUID) (*models.ProjectStanding, error) {
	row, err := repo.db(ctx).GetProjectRequirements(ctx, projectID)
	return database.One(row, err, repo.dbe, func(src sqlc.GetProjectRequirementsRow) models.ProjectStanding {
		return models.ProjectStanding{
			ProjectID: src.ProjectID, ProjectName: src.ProjectName, OwnerID: src.OwnerID, Blocked: src.Blocked,
			Requirements: []models.RequirementStatus{
				{Requirement: models.RequiresVerifiedDomain, Met: src.VerifiedDomain},
				{Requirement: models.RequiresTerms, Met: src.Terms},
				{Requirement: models.RequiresPrivacyPolicy, Met: src.PrivacyPolicy},
				{Requirement: models.RequiresLegalIdentity, Met: src.LegalIdentity},
				{Requirement: models.RequiresSupportEmail, Met: src.SupportEmail},
				{Requirement: models.RequiresDataProtectionContact, Met: src.DataProtectionContact},
				{Requirement: models.RequiresAgreement, Met: src.Agreement},
			},
		}
	})
}

func mapState(src sqlc.ProjectVerification) models.VerificationState {
	out := models.VerificationState{
		Verified: src.Verified, VerifiedSince: src.VerifiedSince, GraceEndsAt: src.GraceEndsAt, GraceToldAt: src.GraceToldAt,
		GraceRemindedAt: src.GraceRemindedAt, LapsedAt: src.LapsedAt, LimitWarnedAt: src.LimitWarnedAt,
	}
	if src.GraceReason != nil {
		out.GraceReason = new(models.GraceReason(*src.GraceReason))
	}
	return out
}

func (repo *Repo) State(ctx context.Context, projectID uuid.UUID) (models.VerificationState, error) {
	row, err := repo.db(ctx).GetProjectVerification(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.VerificationState{}, nil
	}
	return mapState(row), repo.dbe(err)
}

func (repo *Repo) LockState(ctx context.Context, projectID uuid.UUID) (models.VerificationState, error) {
	err := repo.db(ctx).EnsureProjectVerification(ctx, projectID)
	if err != nil {
		return models.VerificationState{}, repo.dbe(err)
	}
	row, err := repo.db(ctx).LockProjectVerification(ctx, projectID)
	return mapState(row), repo.dbe(err)
}

func (repo *Repo) SaveState(ctx context.Context, projectID uuid.UUID, s models.VerificationState) error {
	return repo.dbe(repo.db(ctx).SaveProjectVerification(ctx, sqlc.SaveProjectVerificationParams{
		ProjectID: projectID, Verified: s.Verified, VerifiedSince: s.VerifiedSince, GraceReason: (*string)(s.GraceReason),
		GraceEndsAt: s.GraceEndsAt, GraceToldAt: s.GraceToldAt, GraceRemindedAt: s.GraceRemindedAt,
		LapsedAt: s.LapsedAt, LimitWarnedAt: s.LimitWarnedAt,
	}))
}

func (repo *Repo) Verifiable(ctx context.Context) ([]uuid.UUID, error) {
	list, err := repo.db(ctx).ListVerifiableProjects(ctx)
	return list, repo.dbe(err)
}

func (repo *Repo) OwnedBy(ctx context.Context, ownerID uuid.UUID) ([]uuid.UUID, error) {
	list, err := repo.db(ctx).ListOwnedProjectIDs(ctx, &ownerID)
	return list, repo.dbe(err)
}

func (repo *Repo) ActiveEmail(ctx context.Context, actorID uuid.UUID) (*string, error) {
	email, err := repo.db(ctx).GetActiveHumanEmail(ctx, actorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nobody to write to is an answer here
	}
	return email, repo.dbe(err)
}

// ── the limit ─────────────────────────────────────────────────────────────

func (repo *Repo) ExemptFromLimit(ctx context.Context, projectID uuid.UUID) (bool, error) {
	exempt, err := repo.db(ctx).IsExemptFromUserLimit(ctx, projectID)
	return exempt, repo.dbe(err)
}

func (repo *Repo) LockSignUps(ctx context.Context, projectID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).LockProjectSignUps(ctx, projectID))
}

func (repo *Repo) CountPeople(ctx context.Context, projectID uuid.UUID, most int) (int, error) {
	n, err := repo.db(ctx).CountProjectHumans(ctx, sqlc.CountProjectHumansParams{ProjectID: &projectID, Lim: most})
	return n, repo.dbe(err)
}
