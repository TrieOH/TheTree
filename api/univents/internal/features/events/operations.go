package events

import (
	"context"
	"errors"
	"log/slog"
	"univents/errs"
	"univents/internal/accounts"
	"univents/internal/authz"
	"univents/internal/features/badges"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB       *sqlc.DB
	Accounts accounts.Finder
	Badges   *badges.Operations
	Authz    *authz.Service
	Tx       database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) AddEventMember(ctx context.Context, eventID uuid.UUID, payload models.AddEventMemberInput) (*models.EventMember, error) {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	minRole := models.EventMemberRoleAdmin
	if payload.Role == models.EventMemberRoleOwner {
		minRole = models.EventMemberRoleOwner
	}
	err = o.Authz.Event(ctx, eventID, minRole)
	if err != nil {
		return nil, err
	}

	actor, err := o.Accounts.GetByEmail(ctx, payload.Email)
	if errors.Is(err, accounts.ErrNotFound) {
		return nil, errs.ErrMemberAccountNotFound
	}
	if err != nil {
		return nil, err
	}

	member, err := o.DB.AddEventMember(ctx, sqlc.AddEventMemberParams{EventID: eventID, UserID: actor.ID, Role: payload.Role})
	if err != nil {
		return nil, err
	}

	err = o.Badges.AwardStaffBadgesForUser(ctx, eventID, actor.ID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to award staff badges",
			slog.String("event_id", eventID.String()),
			slog.String("user_id", actor.ID.String()),
			telemetry.Err(err))
	}
	return member, nil
}

func (o *Operations) CreateEvent(ctx context.Context, caller *idx.Identity, payload models.CreateEventInput) (*models.Event, error) {
	var created *models.Event
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		created, err = o.DB.CreateEvent(ctx, sqlc.CreateEventParams{
			OwnerID:      caller.Sub.ID,
			FullName:     payload.FullName,
			Acronym:      payload.Acronym,
			Slug:         payload.Slug,
			Description:  payload.Description,
			Status:       models.EventStatusDraft,
			ContactEmail: payload.ContactEmail,
		})
		if err != nil {
			return err
		}
		_, err = o.DB.AddEventMember(ctx, sqlc.AddEventMemberParams{EventID: created.ID, UserID: caller.Sub.ID, Role: models.EventMemberRoleOwner})
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (o *Operations) DiscontinueEvent(ctx context.Context, eventID uuid.UUID) error {
	event, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return err
	}
	if event.Status != models.EventStatusActive {
		return errs.ErrEventNotActive
	}
	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}
	return o.DB.DiscontinueEvent(ctx, eventID)
}

func (o *Operations) GetEventBySlug(ctx context.Context, eventSlug string) (*models.Event, error) {
	return o.DB.GetEventBySlug(ctx, eventSlug)
}

func (o *Operations) ListJoinedEvents(ctx context.Context, caller *idx.Identity) ([]models.Event, error) {
	return o.DB.ListJoinedEvents(ctx, caller.Sub.ID)
}

func (o *Operations) ListOwnedEvents(ctx context.Context, caller *idx.Identity) ([]models.Event, error) {
	return o.DB.ListOwnedEvents(ctx, caller.Sub.ID)
}

func (o *Operations) ListPublicEvents(ctx context.Context) ([]models.Event, error) {
	return o.DB.ListPublicEvents(ctx)
}

func (o *Operations) ListEventMembers(ctx context.Context, eventID uuid.UUID) ([]models.EventMember, error) {
	_, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}
	return o.DB.ListEventMembers(ctx, eventID)
}

// PatchEvent updates the event's details. An optional field the payload leaves
// out keeps its value, and one sent as null is cleared.
func (o *Operations) PatchEvent(ctx context.Context, payload models.PatchEventInput) (*models.Event, error) {
	_, err := o.DB.GetEventByID(ctx, payload.EventID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.Event(ctx, payload.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.PatchEvent(ctx, sqlc.PatchEventParams{
		ID:       payload.EventID,
		FullName: payload.FullName, Slug: payload.Slug,
		SetAcronym: payload.Acronym.Set, Acronym: payload.Acronym.Value,
		SetDescription: payload.Description.Set, Description: payload.Description.Value,
		SetLogoUrl: payload.LogoURL.Set, LogoUrl: payload.LogoURL.Value,
		SetBannerUrl: payload.BannerURL.Set, BannerUrl: payload.BannerURL.Value,
		SetContactEmail: payload.ContactEmail.Set, ContactEmail: payload.ContactEmail.Value,
	})
}

func (o *Operations) PublishEvent(ctx context.Context, eventID uuid.UUID) error {
	event, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return err
	}
	if event.Status != models.EventStatusDraft {
		return errs.ErrEventNotDraft
	}
	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}
	return o.DB.PublishEvent(ctx, eventID)
}

func (o *Operations) RemoveEventMember(ctx context.Context, eventID, userID uuid.UUID) error {
	event, err := o.DB.GetEventByID(ctx, eventID)
	if err != nil {
		return err
	}
	err = o.Authz.Event(ctx, eventID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}
	if userID == event.OwnerID {
		return errs.ErrRemoveEventOwner
	}

	// only an owner removes another owner; removing someone who isn't a
	// member stays a no-op
	member, err := o.DB.GetEventMember(ctx, sqlc.GetEventMemberParams{EventID: eventID, UserID: userID})
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil && member.Role == models.EventMemberRoleOwner {
		err = o.Authz.Event(ctx, eventID, models.EventMemberRoleOwner)
		if err != nil {
			return err
		}
	}

	err = o.DB.RemoveEventMember(ctx, sqlc.RemoveEventMemberParams{EventID: eventID, UserID: userID})
	if err != nil {
		return err
	}

	err = o.Badges.RevokeStaffBadgesForUser(ctx, eventID, userID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to revoke staff badges",
			slog.String("event_id", eventID.String()),
			slog.String("user_id", userID.String()),
			telemetry.Err(err))
	}
	return nil
}
