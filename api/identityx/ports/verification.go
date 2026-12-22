package ports

import (
	"context"
	"uuid"

	"IdentityX/models"
)

// VerificationRepo is what a project's verification is made of, and the
// limit on the ones without it.
type VerificationRepo interface {
	// Standing is what the project has of the requirements.
	Standing(ctx context.Context, projectID uuid.UUID) (*models.ProjectStanding, error)
	// State is what was last seen, the zero value for nothing.
	State(ctx context.Context, projectID uuid.UUID) (models.VerificationState, error)
	// LockState is State, held until the transaction ends.
	LockState(ctx context.Context, projectID uuid.UUID) (models.VerificationState, error)
	SaveState(ctx context.Context, projectID uuid.UUID, state models.VerificationState) error
	// Verifiable are the active projects that no ban closes.
	Verifiable(ctx context.Context) ([]uuid.UUID, error)
	// OwnedBy are the active projects a person answers for.
	OwnedBy(ctx context.Context, ownerID uuid.UUID) ([]uuid.UUID, error)
	// ActiveEmail is where to write to an account, nil when it isn't active.
	ActiveEmail(ctx context.Context, actorID uuid.UUID) (*string, error)

	// ExemptFromLimit is whether any number of people can sign up.
	ExemptFromLimit(ctx context.Context, projectID uuid.UUID) (bool, error)
	// LockSignUps lets one sign-up at a time into the project, until the
	// transaction ends.
	LockSignUps(ctx context.Context, projectID uuid.UUID) error
	// CountPeople counts the accounts of people in the project, up to most.
	CountPeople(ctx context.Context, projectID uuid.UUID, most int) (int, error)
}

// ProjectContactRepo keeps whom a project's users can write to.
type ProjectContactRepo interface {
	// ConfirmSupportEmail is false when email isn't the project's support
	// email any more.
	ConfirmSupportEmail(ctx context.Context, projectID uuid.UUID, email string) (bool, error)
	// SetDataProtectionContact replaces the contact, or clears it with nil.
	SetDataProtectionContact(ctx context.Context, projectID uuid.UUID, contact *models.DataProtectionContact) (*models.Project, error)
	// PublicDataProtectionContact is what the project's privacy policy shows,
	// nil without one.
	PublicDataProtectionContact(ctx context.Context, projectID uuid.UUID) (*models.DataProtectionContact, error)
}
