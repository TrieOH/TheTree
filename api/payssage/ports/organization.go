package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type OrganizationRepo interface {
	Create(ctx context.Context, toCreate models.Organization) (*models.Organization, error)
	GetByID(ctx context.Context, orgID uuid.UUID) (*models.Organization, error)
	ListOwned(ctx context.Context, userID uuid.UUID, deleted bool) ([]models.Organization, error)
	ListJoined(ctx context.Context, userID uuid.UUID) ([]models.Organization, error)
	AddMember(ctx context.Context, toAdd models.OrganizationMember) error
	SetRole(ctx context.Context, memberID, orgID uuid.UUID, role models.OrganizationRole) (*models.OrganizationMember, error)
	// HandOver moves the organization and its wallets, if from still owns it.
	HandOver(ctx context.Context, orgID, from, to uuid.UUID) error
	RemoveMember(ctx context.Context, memberID, orgID uuid.UUID) error
	GetMember(ctx context.Context, memberID, orgID uuid.UUID) (*models.OrganizationMember, error)
	GetAccess(ctx context.Context, actorID, orgID uuid.UUID) (models.Access, error)
	ListMembers(ctx context.Context, orgID uuid.UUID) ([]models.OrganizationMember, error)
}
