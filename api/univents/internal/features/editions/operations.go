// Package editions is the editions feature: its repo, handlers and
// operations. Build wires it.
package editions

import (
	"context"
	"log/slog"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	Events   ports.EventRepo
	Editions ports.EditionRepo
	Badges   ports.BadgeEditionOps
	Authz    *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateEdition(ctx context.Context, payload models.CreateEditionInput) (*models.Edition, error) {
	event, err := o.Events.GetByID(ctx, payload.EventID)
	if err != nil {
		return nil, err
	}

	ident, err := o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	edition := &models.Edition{
		EventID:   payload.EventID,
		Name:      payload.Name,
		Slug:      payload.Slug,
		IsDraft:   true,
		StartsAt:  payload.StartsAt,
		EndsAt:    payload.EndsAt,
		CreatedBy: ident.Sub.ID,
	}

	return o.Editions.Create(ctx, edition)
}

func (o *Operations) GetActiveEdition(ctx context.Context, eventID uuid.UUID) (*models.Edition, error) {
	return o.Editions.GetActive(ctx, eventID)
}

func (o *Operations) GetEditionBySlug(ctx context.Context, eventSlug, editionSlug string) (*models.Edition, error) {
	event, err := o.Events.GetBySlug(ctx, eventSlug)
	if err != nil {
		return nil, err
	}

	edition, err := o.Editions.GetBySlug(ctx, event.ID, editionSlug)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Edition(edition.ID), cachetags.Event(event.ID))
	return edition, nil
}

func (o *Operations) ListPastEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	return o.Editions.GetPast(ctx, eventID)
}

func (o *Operations) ListUpcomingEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	return o.Editions.GetUpcoming(ctx, eventID)
}

func (o *Operations) ListDraftEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	return o.Editions.ListDraft(ctx, event.ID)
}

func (o *Operations) ListPublic(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	return o.Editions.ListPublic(ctx, event.ID)
}

// Patch updates the edition's details. An optional field the payload leaves
// out keeps its value, and one sent as null is cleared.
func (o *Operations) Patch(ctx context.Context, payload models.PatchEditionInput) (*models.Edition, error) {
	existing, err := o.Editions.GetByID(ctx, payload.EditionID)
	if err != nil {
		return nil, err
	}

	event, err := o.Events.GetByID(ctx, existing.EventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	edition := &models.Edition{
		Name:                payload.Name,
		Slug:                payload.Slug,
		Tagline:             payload.Tagline.Or(existing.Tagline),
		Description:         payload.Description.Or(existing.Description),
		RegistrationOpensAt: payload.RegistrationOpensAt.Or(existing.RegistrationOpensAt),
		StartsAt:            payload.StartsAt,
		EndsAt:              payload.EndsAt,
		LocationName:        payload.LocationName.Or(existing.LocationName),
		LocationAddress:     payload.LocationDescription.Or(existing.LocationAddress),
		LogoURL:             payload.LogoURL.Or(existing.LogoURL),
		BannerURL:           payload.BannerURL.Or(existing.BannerURL),
		ContactEmail:        payload.ContactEmail.Or(existing.ContactEmail),
	}

	return o.Editions.Patch(ctx, existing.ID, edition)
}

// Publish publishes a draft edition and answers the event it belongs to.
func (o *Operations) Publish(ctx context.Context, editionID uuid.UUID) (eventID uuid.UUID, err error) {
	edition, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return uuid.UUID{}, err
	}

	if !edition.IsDraft {
		return uuid.UUID{}, errs.ErrEditionAlreadyPublished
	}

	event, err := o.Events.GetByID(ctx, edition.EventID)
	if err != nil {
		return uuid.UUID{}, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return uuid.UUID{}, err
	}

	err = o.Editions.Publish(ctx, editionID)
	if err != nil {
		return uuid.UUID{}, err
	}

	err = o.Badges.AwardStaffBadgesForEdition(ctx, editionID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to award staff badges for edition",
			slog.String("edition_id", editionID.String()),
			telemetry.Err(err))
	}

	return event.ID, nil
}

// ListPublicEditions is the listPublicEditions route: ListPublic, tagged so a
// write to the event's editions purges the cached response.
func (o *Operations) ListPublicEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	editions, err := o.ListPublic(ctx, eventID)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.EventEditions(eventID))
	return editions, nil
}

// PublishEdition is the publishEdition route: Publish, then a purge of the
// edition and its event's editions.
func (o *Operations) PublishEdition(ctx context.Context, editionID uuid.UUID) error {
	eventID, err := o.Publish(ctx, editionID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Edition(editionID), cachetags.EventEditions(eventID))
	return nil
}

// PatchEdition is the patchEdition route: Patch, then a purge of the
// edition and its event's editions.
func (o *Operations) PatchEdition(ctx context.Context, payload models.PatchEditionInput) (*models.Edition, error) {
	edition, err := o.Patch(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Edition(edition.ID), cachetags.EventEditions(edition.EventID))
	return edition, nil
}
