// Package ticket_types is the ticket types feature: its repo, handlers and
// operations. Build wires it.
package ticket_types

import (
	"context"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
)

type Deps struct {
	Events      ports.EventRepo
	Editions    ports.EditionRepo
	TicketTypes ports.TicketTypeRepo
	Authz       *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Create(ctx context.Context, payload models.CreateTicketTypeInput) (*models.TicketType, error) {
	edition, err := o.Editions.GetByID(ctx, payload.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	ticketType := &models.TicketType{
		EditionID:   payload.EditionID,
		Name:        payload.Name,
		Description: payload.Description,
		AccessLevel: payload.AccessLevel,
		PriceCents:  payload.PriceCents,
		MaxQuantity: payload.MaxQuantity,
	}

	return o.TicketTypes.Create(ctx, ticketType)
}

func (o *Operations) GetTicketType(ctx context.Context, ticketTypeID uuid.UUID) (*models.TicketType, error) {
	tt, err := o.TicketTypes.GetByID(ctx, ticketTypeID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.TicketType(tt.ID), cachetags.EditionTicketTypes(tt.EditionID))
	return tt, nil
}

func (o *Operations) ListByEdition(ctx context.Context, editionID uuid.UUID) ([]models.TicketType, error) {
	return o.TicketTypes.ListByEdition(ctx, editionID)
}

// Patch updates the ticket type. An optional field the payload leaves out
// keeps its value, and one sent as null is cleared.
func (o *Operations) Patch(ctx context.Context, payload models.PatchTicketTypeInput) (*models.TicketType, error) {
	existing, err := o.TicketTypes.GetByID(ctx, payload.TicketTypeID)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetByID(ctx, existing.EditionID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	ticketType := &models.TicketType{
		Name:        payload.Name,
		Description: payload.Description.Or(existing.Description),
		AccessLevel: payload.AccessLevel,
		PriceCents:  payload.PriceCents,
		MaxQuantity: payload.MaxQuantity.Or(existing.MaxQuantity),
	}

	return o.TicketTypes.Patch(ctx, payload.TicketTypeID, ticketType)
}

// CreateTicketType is the createTicketType route: Create, then a purge of the
// edition's ticket types.
func (o *Operations) CreateTicketType(ctx context.Context, payload models.CreateTicketTypeInput) (*models.TicketType, error) {
	ticketType, err := o.Create(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.EditionTicketTypes(ticketType.EditionID))
	return ticketType, nil
}

// ListTicketTypes is the listTicketTypes route: ListByEdition, tagged with the
// edition's ticket types.
func (o *Operations) ListTicketTypes(ctx context.Context, editionID uuid.UUID) ([]models.TicketType, error) {
	ticketTypes, err := o.ListByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EditionTicketTypes(editionID))
	return ticketTypes, nil
}

// PatchTicketType is the patchTicketType route: Patch, then a purge of the
// ticket type and the edition's ticket types.
func (o *Operations) PatchTicketType(ctx context.Context, payload models.PatchTicketTypeInput) (*models.TicketType, error) {
	ticketType, err := o.Patch(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.TicketType(ticketType.ID), cachetags.EditionTicketTypes(ticketType.EditionID))
	return ticketType, nil
}
