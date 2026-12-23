package ports

import (
	"IdentityX/models"
	"context"
	"uuid"
)

type OrganizationRepo interface {
	Create(ctx context.Context, toCreate models.Organization) (*models.Organization, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Organization, error)
	Update(ctx context.Context, in models.UpdateOrganizationInput) (*models.Organization, error)
	ListMine(ctx context.Context, actorID uuid.UUID) ([]models.MyOrganization, error)
	AddMember(ctx context.Context, toCreate models.OrganizationMember) error
	UpdateMemberRole(ctx context.Context, actorID, orgID uuid.UUID, role models.OrganizationRole) (*models.OrganizationMember, error)
	RemoveMember(ctx context.Context, actorID, orgID uuid.UUID) error
	GetMember(ctx context.Context, actorID, orgID uuid.UUID) (*models.OrganizationMember, error)
	GetRole(ctx context.Context, actorID, orgID uuid.UUID) (models.OrganizationRole, error)
	ListMembers(ctx context.Context, orgID uuid.UUID) ([]models.OrganizationMember, error)
	// TransferOwnership updates the org owner, upserts the new owner's member role,
	// and transfers ownership of the org's projects. Call inside a transaction.
	TransferOwnership(ctx context.Context, orgID, newOwnerID uuid.UUID) error
	HasActiveProjects(ctx context.Context, orgID uuid.UUID) (bool, error)
	OwnsActiveOrganization(ctx context.Context, actorID uuid.UUID) (bool, error)
	SoftDelete(ctx context.Context, orgID uuid.UUID) error
}
