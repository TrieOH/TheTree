package ports

import (
	"IdentityX/models"
	"context"
	"time"
	"uuid"
)

type ActorRepo interface {
	Register(ctx context.Context, toRegister models.Actor) (*models.Actor, error)
	// LockSetup holds the setup lock until the transaction ends; call it
	// inside one, then HasAny.
	LockSetup(ctx context.Context) error
	// HasAny reports whether any actor exists, which is what "set up" means.
	HasAny(ctx context.Context) (bool, error)
	GetByEmail(ctx context.Context, email string, projectID *uuid.UUID) (*models.Actor, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Actor, error)
	// GetByIDForUpdate reads the actor and locks its row until the
	// transaction ends; call it inside one.
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Actor, error)
	List(ctx context.Context, projectID uuid.UUID) ([]models.Actor, error)
	ListPlatform(ctx context.Context) ([]models.Actor, error)
	ListByIDs(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID) ([]models.Actor, error)
	GetProjectServiceAccount(ctx context.Context, id uuid.UUID) (*models.Actor, error)
	UpdateLastLoginAt(ctx context.Context, actorID uuid.UUID) error
	SetVerifiedAt(ctx context.Context, actorID uuid.UUID, at time.Time) error
	UpdatePasswordHash(ctx context.Context, actorID uuid.UUID, hash string) error
	// SetPasswordHashIfUnset sets the first password of an account that has
	// none; false when one is already set (nothing changed).
	SetPasswordHashIfUnset(ctx context.Context, actorID uuid.UUID, hash string) (bool, error)
	// ClearPasswordAndVerify removes an unverified password and marks the
	// account verified, after an OAuth sign-in proved the email.
	ClearPasswordAndVerify(ctx context.Context, actorID uuid.UUID) error
	UpdateEmail(ctx context.Context, actorID uuid.UUID, email string, verifiedAt time.Time) error
	Deactivate(ctx context.Context, actorID uuid.UUID) error
	Reactivate(ctx context.Context, actorID uuid.UUID) error
}

// ActorExportRepo reads the sanitized personal data slices assembled by
// GET /me/export.
type ActorExportRepo interface {
	ListExportExternalIdentities(ctx context.Context, actorID uuid.UUID) ([]models.ExportedExternalIdentity, error)
	ListExportOrganizations(ctx context.Context, actorID uuid.UUID) ([]models.ExportedOrganizationMembership, error)
	ListExportProjects(ctx context.Context, actorID uuid.UUID) ([]models.ExportedProjectMembership, error)
	ListExportLegalAcceptances(ctx context.Context, actorID uuid.UUID) ([]models.ExportedLegalAcceptance, error)
	ListExportNotifications(ctx context.Context, actorID uuid.UUID) ([]models.ExportedNotification, error)
}
