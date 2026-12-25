package ticket_types

import (
	"context"
	"univents/internal/authz"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateTicketType(ctx context.Context, payload models.CreateTicketTypeInput) (*models.TicketType, error) {
	_, err := o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateTicketType(ctx, sqlc.CreateTicketTypeParams{
		EditionID:   payload.EditionID,
		Name:        payload.Name,
		Description: payload.Description,
		AccessLevel: int(payload.AccessLevel),
		Price:       int64(payload.PriceCents),
		MaxQuantity: payload.MaxQuantity,
	})
}

func (o *Operations) GetTicketType(ctx context.Context, ticketTypeID uuid.UUID) (*models.TicketType, error) {
	return o.DB.GetTicketTypeByID(ctx, ticketTypeID)
}

func (o *Operations) ListTicketTypes(ctx context.Context, editionID uuid.UUID) ([]models.TicketType, error) {
	return o.DB.ListTicketTypesByEdition(ctx, editionID)
}

// PatchTicketType updates the ticket type. An optional field the payload
// leaves out keeps its value, and one sent as null is cleared.
func (o *Operations) PatchTicketType(ctx context.Context, payload models.PatchTicketTypeInput) (*models.TicketType, error) {
	existing, err := o.DB.GetTicketTypeByID(ctx, payload.TicketTypeID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, existing.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.PatchTicketType(ctx, sqlc.PatchTicketTypeParams{
		ID:   payload.TicketTypeID,
		Name: payload.Name, AccessLevel: (*int)(payload.AccessLevel), Price: (*int64)(payload.PriceCents),
		SetDescription: payload.Description.Set, Description: payload.Description.Value,
		SetMaxQuantity: payload.MaxQuantity.Set, MaxQuantity: payload.MaxQuantity.Value,
	})
}
