package ports

import (
	"IdentityX/models"
	"context"
	"time"
	"uuid"
)

type ProjectRepo interface {
	Create(ctx context.Context, project models.Project) (*models.Project, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error)
	Update(ctx context.Context, in models.UpdateProjectInput) (*models.Project, error)
	// ListAll returns every project, platform or tenant — the Key-lifecycle
	// module's EnsureAll crosses it to provision every scope.
	ListAll(ctx context.Context) ([]models.Project, error)
	ListByOrganization(ctx context.Context, orgID uuid.UUID) ([]models.Project, error)
	ListJoined(ctx context.Context, userID uuid.UUID) ([]models.Project, error)
	ListOwned(ctx context.Context, userID uuid.UUID) ([]models.Project, error)
	AddMember(ctx context.Context, toCreate models.ProjectMember) error
	UpsertMemberRole(ctx context.Context, toUpsert models.ProjectMember) error
	UpdateMemberRole(ctx context.Context, actorID, projectID uuid.UUID, role models.ProjectRole) (*models.ProjectMember, error)
	RemoveMember(ctx context.Context, actorID, projectID uuid.UUID) error
	RemoveMembersInOrganization(ctx context.Context, projectID, orgID uuid.UUID) error
	GetMember(ctx context.Context, actorID, projectID uuid.UUID) (*models.ProjectMember, error)
	GetRole(ctx context.Context, actorID, projectID uuid.UUID) (models.ProjectRole, error)
	ListMembers(ctx context.Context, projectID uuid.UUID) ([]models.ProjectMember, error)
	Transfer(ctx context.Context, projectID uuid.UUID, organizationID *uuid.UUID, ownerID uuid.UUID) (*models.Project, error)
	// LegalIdentity is who answers for the project, sealed.
	LegalIdentity(ctx context.Context, projectID uuid.UUID) (*models.StoredLegalIdentity, error)
	SetLegalIdentity(ctx context.Context, identity models.StoredLegalIdentity) (*models.StoredLegalIdentity, error)
	DeleteLegalIdentity(ctx context.Context, projectID uuid.UUID) error
	SoftDelete(ctx context.Context, projectID uuid.UUID) error
	DeactivatePersonalByOwner(ctx context.Context, ownerID uuid.UUID) error
	ReactivatePersonalByOwner(ctx context.Context, ownerID uuid.UUID) error
}

// ProjectDirectoryRepo reads what the public may know of the projects, and
// nothing else.
type ProjectDirectoryRepo interface {
	// ListListed lists projects older than before, newest first, whose public
	// fields contain q.
	ListListed(ctx context.Context, q string, before *uuid.UUID, limit int) ([]models.ListedProject, error)
	GetListed(ctx context.Context, id uuid.UUID) (*models.ListedProjectPage, error)
}

// ProjectDomainRepo is the domain-verification side of a project: the
// projects feature verifies, the recheck job re-verifies.
type ProjectDomainRepo interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.Project, error)
	// SetDomain replaces the project's domain and token (both nil clears
	// it) and drops any verification.
	SetDomain(ctx context.Context, id uuid.UUID, domain, token *string) (*models.Project, error)
	// GetVerifiedDomainHolder is the project holding domain verified;
	// ErrProjectNotFound when none does.
	GetVerifiedDomainHolder(ctx context.Context, domain string) (*models.Project, error)
	// MarkDomainVerified verifies the project's domain if it's still domain.
	MarkDomainVerified(ctx context.Context, id uuid.UUID, domain string, now time.Time) (*models.Project, error)
	UnverifyDomain(ctx context.Context, id uuid.UUID) error
	ListVerifiedDomains(ctx context.Context) ([]models.Project, error)
	RecordDomainCheck(ctx context.Context, id uuid.UUID, checkedAt time.Time, failedAt *time.Time) error
}
