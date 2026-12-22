package actors

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var (
	_ ports.ActorRepo       = (*Repo)(nil)
	_ ports.ActorExportRepo = (*Repo)(nil)
)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrActorNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapActor(src sqlc.Actor) models.Actor {
	return models.Actor{
		ID:            src.ID,
		ProjectID:     src.ProjectID,
		AuthMethod:    models.AuthMethod(src.AuthMethod),
		VerifiedAt:    src.VerifiedAt,
		PasswordHash:  src.PasswordHash,
		Email:         src.Email,
		Type:          models.ActorType(src.Type),
		Metadata:      src.Metadata,
		LastLoginAt:   src.LastLoginAt,
		CreatedAt:     src.CreatedAt,
		UpdatedAt:     src.UpdatedAt,
		DeactivatedAt: src.DeactivatedAt,
		DeletedAt:     src.DeletedAt,
	}
}

func (repo *Repo) GetByEmail(ctx context.Context, email string, projectID *uuid.UUID) (*models.Actor, error) {
	sqlcActor, err := repo.db(ctx).GetActorByEmail(ctx, sqlc.GetActorByEmailParams{
		Email:     email,
		ProjectID: projectID,
	})
	return database.One(sqlcActor, err, repo.dbe, mapActor)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Actor, error) {
	sqlcActor, err := repo.db(ctx).GetActorByID(ctx, id)
	return database.One(sqlcActor, err, repo.dbe, mapActor)
}

func (repo *Repo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Actor, error) {
	sqlcActor, err := repo.db(ctx).GetActorByIDForUpdate(ctx, id)
	return database.One(sqlcActor, err, repo.dbe, mapActor)
}

func (repo *Repo) GetProjectServiceAccount(ctx context.Context, id uuid.UUID) (*models.Actor, error) {
	sqlcActor, err := repo.db(ctx).GetProjectServiceAccount(ctx, &id)
	return database.One(sqlcActor, err, repo.dbe, mapActor)
}

func (repo *Repo) List(ctx context.Context, projectID uuid.UUID) ([]models.Actor, error) {
	sqlcActors, err := repo.db(ctx).ListActorsFromProject(ctx, &projectID)
	return database.Many(sqlcActors, err, repo.dbe, mapActor)
}

func (repo *Repo) ListPlatform(ctx context.Context) ([]models.Actor, error) {
	sqlcActors, err := repo.db(ctx).ListPlatformActors(ctx)
	return database.Many(sqlcActors, err, repo.dbe, mapActor)
}

func (repo *Repo) ListByIDs(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID) ([]models.Actor, error) {
	sqlcActors, err := repo.db(ctx).ListActorsByIDsFromProject(ctx, sqlc.ListActorsByIDsFromProjectParams{
		ProjectID: &projectID,
		ActorIds:  actorIDs,
	})
	return database.Many(sqlcActors, err, repo.dbe, mapActor)
}

func (repo *Repo) LockSetup(ctx context.Context) error {
	err := repo.db(ctx).LockSetup(ctx)
	if err != nil {
		return repo.dbe(err)
	}
	return nil
}

func (repo *Repo) HasAny(ctx context.Context) (bool, error) {
	exists, err := repo.db(ctx).HasAnyActor(ctx)
	if err != nil {
		return false, repo.dbe(err)
	}
	return exists, nil
}

func (repo *Repo) Register(ctx context.Context, toRegister models.Actor) (*models.Actor, error) {
	sqlcActor, err := repo.db(ctx).RegisterActor(ctx, sqlc.RegisterActorParams{
		ProjectID:    toRegister.ProjectID,
		AuthMethod:   string(toRegister.AuthMethod),
		PasswordHash: toRegister.PasswordHash,
		Email:        toRegister.Email,
		Type:         string(toRegister.Type),
		Metadata:     toRegister.Metadata,
		VerifiedAt:   toRegister.VerifiedAt,
	})
	return database.One(sqlcActor, err, repo.dbe, mapActor)
}

func (repo *Repo) UpdateLastLoginAt(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).UpdateActorLastLoginAt(ctx, actorID))
}

func (repo *Repo) SetVerifiedAt(ctx context.Context, actorID uuid.UUID, at time.Time) error {
	verifiedAt := at
	err := repo.db(ctx).UpdateActorVerifiedAt(ctx, sqlc.UpdateActorVerifiedAtParams{
		ActorID:    actorID,
		VerifiedAt: &verifiedAt,
	})
	return repo.dbe(err)
}

func (repo *Repo) UpdatePasswordHash(ctx context.Context, actorID uuid.UUID, hash string) error {
	passwordHash := hash
	err := repo.db(ctx).UpdateActorPasswordHash(ctx, sqlc.UpdateActorPasswordHashParams{
		ActorID:      actorID,
		PasswordHash: &passwordHash,
	})
	return repo.dbe(err)
}

func (repo *Repo) SetPasswordHashIfUnset(ctx context.Context, actorID uuid.UUID, hash string) (bool, error) {
	n, err := repo.db(ctx).SetActorPasswordHashIfUnset(ctx, sqlc.SetActorPasswordHashIfUnsetParams{
		ActorID:      actorID,
		PasswordHash: &hash,
	})
	if err != nil {
		return false, repo.dbe(err)
	}
	return n > 0, nil
}

func (repo *Repo) ClearPasswordAndVerify(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).ClearActorPasswordAndVerify(ctx, actorID))
}

func (repo *Repo) UpdateEmail(ctx context.Context, actorID uuid.UUID, email string, verifiedAt time.Time) error {
	e := email
	v := verifiedAt
	err := repo.db(ctx).UpdateActorEmail(ctx, sqlc.UpdateActorEmailParams{
		ActorID:    actorID,
		Email:      &e,
		VerifiedAt: &v,
	})
	return repo.dbe(err)
}

func (repo *Repo) Deactivate(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).DeactivateActor(ctx, actorID))
}

func (repo *Repo) Reactivate(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).ReactivateActor(ctx, actorID))
}

func (repo *Repo) ListExportExternalIdentities(ctx context.Context, actorID uuid.UUID) ([]models.ExportedExternalIdentity, error) {
	rows, err := repo.db(ctx).ListExportExternalIdentitiesByActorID(ctx, actorID)
	return database.Many(rows, err, repo.dbe, func(r sqlc.ListExportExternalIdentitiesByActorIDRow) models.ExportedExternalIdentity {
		return models.ExportedExternalIdentity{
			Provider:  models.OAuthProvider(r.Provider),
			Email:     r.Email,
			CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
		}
	})
}

func (repo *Repo) ListExportOrganizations(ctx context.Context, actorID uuid.UUID) ([]models.ExportedOrganizationMembership, error) {
	rows, err := repo.db(ctx).ListExportOrganizationsByActorID(ctx, actorID)
	return database.Many(rows, err, repo.dbe, func(r sqlc.ListExportOrganizationsByActorIDRow) models.ExportedOrganizationMembership {
		return models.ExportedOrganizationMembership{
			OrganizationID: r.OrganizationID,
			Name:           r.Name,
			Slug:           r.Slug,
			Role:           models.OrganizationRole(r.Role),
			JoinedAt:       r.JoinedAt,
		}
	})
}

func (repo *Repo) ListExportProjects(ctx context.Context, actorID uuid.UUID) ([]models.ExportedProjectMembership, error) {
	rows, err := repo.db(ctx).ListExportProjectsByActorID(ctx, actorID)
	return database.Many(rows, err, repo.dbe, func(r sqlc.ListExportProjectsByActorIDRow) models.ExportedProjectMembership {
		return models.ExportedProjectMembership{
			ProjectID: r.ProjectID,
			Name:      r.Name,
			BrandSlug: r.BrandSlug,
			Role:      models.ProjectRole(r.Role),
			JoinedAt:  r.JoinedAt,
		}
	})
}

func (repo *Repo) ListExportLegalAcceptances(ctx context.Context, actorID uuid.UUID) ([]models.ExportedLegalAcceptance, error) {
	rows, err := repo.db(ctx).ListExportLegalAcceptancesByActorID(ctx, actorID)
	return database.Many(rows, err, repo.dbe, func(r sqlc.ListExportLegalAcceptancesByActorIDRow) models.ExportedLegalAcceptance {
		return models.ExportedLegalAcceptance{
			ProjectID:   r.ProjectID,
			Kind:        models.LegalDocumentKind(r.Kind),
			Version:     models.LegalVersion{Major: r.Major, Revision: r.Revision},
			Language:    models.LegalLanguage(r.Language),
			ContentHash: r.ContentHash,
			Source:      models.LegalAcceptanceSource(r.Source),
			AcceptedAt:  r.AcceptedAt,
		}
	})
}

func (repo *Repo) ListExportNotifications(ctx context.Context, actorID uuid.UUID) ([]models.ExportedNotification, error) {
	rows, err := repo.db(ctx).ListExportNotificationsByActorID(ctx, actorID)
	return database.Many(rows, err, repo.dbe, func(r sqlc.ListExportNotificationsByActorIDRow) models.ExportedNotification {
		return models.ExportedNotification{
			ID:        r.ID,
			Kind:      r.Kind,
			Category:  models.NotificationCategory(r.Category),
			Payload:   r.Payload,
			ReadAt:    r.ReadAt,
			CreatedAt: r.CreatedAt,
		}
	})
}
