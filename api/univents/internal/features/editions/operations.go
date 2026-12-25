package editions

import (
	"context"
	"log/slog"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/internal/features/badges"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB     *sqlc.DB
	Badges *badges.Operations
	Authz  *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateEdition(ctx context.Context, caller *idx.Identity, payload models.CreateEditionInput) (*models.Edition, error) {
	_, err := o.DB.GetEventByID(ctx, payload.EventID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Event(ctx, payload.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.CreateEdition(ctx, sqlc.CreateEditionParams{
		EventID:     payload.EventID,
		EditionName: payload.Name,
		Slug:        string(payload.Slug),
		StartsAt:    payload.StartsAt,
		EndsAt:      payload.EndsAt,
		CreatedBy:   caller.Sub.ID,
	})
}

func (o *Operations) GetActiveEdition(ctx context.Context, eventID uuid.UUID) (*models.Edition, error) {
	return o.DB.GetActiveEdition(ctx, eventID)
}

func (o *Operations) GetEditionBySlug(ctx context.Context, eventSlug, editionSlug string) (*models.Edition, error) {
	event, err := o.DB.GetEventBySlug(ctx, eventSlug)
	if err != nil {
		return nil, err
	}
	return o.DB.GetEditionBySlug(ctx, sqlc.GetEditionBySlugParams{Slug: editionSlug, EventID: event.ID})
}

func (o *Operations) ListPastEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	return o.DB.GetPastEditions(ctx, eventID)
}

func (o *Operations) ListUpcomingEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	return o.DB.GetUpcomingEditions(ctx, eventID)
}

func (o *Operations) ListDraftEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}
	return o.DB.ListDraftEditions(ctx, eventID)
}

func (o *Operations) ListPublicEditions(ctx context.Context, eventID uuid.UUID) ([]models.Edition, error) {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	return o.DB.ListPublicEditions(ctx, eventID)
}

// PatchEdition updates the edition's details. An optional field the payload
// leaves out keeps its value, and one sent as null is cleared.
func (o *Operations) PatchEdition(ctx context.Context, payload models.PatchEditionInput) (*models.Edition, error) {
	_, err := o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.PatchEdition(ctx, sqlc.PatchEditionParams{
		ID:          payload.EditionID,
		EditionName: payload.Name, Slug: (*string)(payload.Slug), StartsAt: payload.StartsAt, EndsAt: payload.EndsAt,
		SetTagline: payload.Tagline.Set, Tagline: payload.Tagline.Value,
		SetDescription: payload.Description.Set, Description: payload.Description.Value,
		SetRegistrationOpensAt: payload.RegistrationOpensAt.Set, RegistrationOpensAt: payload.RegistrationOpensAt.Value,
		SetLocationName: payload.LocationName.Set, LocationName: payload.LocationName.Value,
		SetLocationAddress: payload.LocationDescription.Set, LocationAddress: payload.LocationDescription.Value,
		SetLogoUrl: payload.LogoURL.Set, LogoUrl: (*string)(payload.LogoURL.Value),
		SetBannerUrl: payload.BannerURL.Set, BannerUrl: (*string)(payload.BannerURL.Value),
		SetContactEmail: payload.ContactEmail.Set, ContactEmail: (*string)(payload.ContactEmail.Value),
	})
}

func (o *Operations) PublishEdition(ctx context.Context, editionID uuid.UUID) error {
	edition, err := o.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return err
	}
	if !edition.IsDraft {
		return errs.ErrEditionAlreadyPublished
	}
	err = o.Authz.Event(ctx, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	err = o.DB.PublishEdition(ctx, editionID)
	if err != nil {
		return err
	}
	err = o.Badges.AwardStaffBadgesForEdition(ctx, editionID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to award staff badges for edition",
			slog.String("edition_id", editionID.String()),
			telemetry.Err(err))
	}
	httpcache.Purge(ctx, cachetags.Edition(editionID), cachetags.EventEditions(edition.EventID))
	return nil
}
