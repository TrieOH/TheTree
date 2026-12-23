package ports

import (
	"context"
	"encoding/json"
	"univents/models"
	"uuid"
)

type BadgeTemplateRepo interface {
	Create(ctx context.Context, template *models.BadgeTemplate) (*models.BadgeTemplate, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.BadgeTemplate, error)
	ListByEdition(ctx context.Context, editionID uuid.UUID) ([]models.BadgeTemplate, error)
	ListByEditionIDs(ctx context.Context, editionIDs []uuid.UUID) ([]models.BadgeTemplate, error)
	Update(ctx context.Context, id uuid.UUID, name string, designData json.RawMessage) (*models.BadgeTemplate, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type BadgeEmissionRepo interface {
	Upsert(ctx context.Context, emission *models.BadgeEmission) (*models.BadgeEmission, error)
	Revoke(ctx context.Context, editionID, userID uuid.UUID, origin models.BadgeEmissionOrigin, reason string) error
	RevokeByRegistration(ctx context.Context, registrationID uuid.UUID, reason string) error
	GetEmission(ctx context.Context, id uuid.UUID) (*models.BadgeEmission, error)
	MarkEmailSent(ctx context.Context, id uuid.UUID) error
	ListViewsByUser(ctx context.Context, userID uuid.UUID) ([]models.BadgeEmissionView, error)
	ListViewsByEdition(ctx context.Context, editionID uuid.UUID) ([]models.BadgeEmissionView, error)
}

type BadgeStaffOps interface {
	AwardStaffBadgesForUser(ctx context.Context, eventID, userID uuid.UUID) error
	RevokeStaffBadgesForUser(ctx context.Context, eventID, userID uuid.UUID) error
}

type BadgeEditionOps interface {
	AwardStaffBadgesForEdition(ctx context.Context, editionID uuid.UUID) error
}
