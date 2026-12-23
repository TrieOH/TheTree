// Package events is the events feature: its repo, handlers and operations.
// Build wires it.
package events

import (
	"context"
	"errors"
	"lib/objectstorage"
	"log/slog"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/cachetags"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Events ports.EventRepo
	Obj    *objectstorage.Client
	Actors ports.ActorResolver
	Badges ports.BadgeStaffOps
	Authz  *authz.Service
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) AddEventMember(ctx context.Context, eventID uuid.UUID, payload models.AddEventMemberInput) (*models.EventMember, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	// only an owner grants the owner role
	minRole := models.EventMemberRoleAdmin
	if payload.Role == models.EventMemberRoleOwner {
		minRole = models.EventMemberRoleOwner
	}
	_, err = o.Authz.Event(ctx, event.ID, minRole)
	if err != nil {
		return nil, err
	}

	actor, err := o.Actors.GetByEmail(ctx, payload.Email)
	if errors.Is(err, ports.ErrActorNotFound) {
		return nil, errs.ErrMemberAccountNotFound
	}
	if err != nil {
		return nil, err
	}

	member, err := o.Events.AddEventMember(ctx, eventID, actor.ID, payload.Role)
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

func (o *Operations) CreateEvent(ctx context.Context, payload models.CreateEventInput) (*models.Event, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	event := &models.Event{
		OwnerID:      ident.Sub.ID,
		FullName:     payload.FullName,
		Acronym:      payload.Acronym,
		Slug:         payload.Slug,
		Description:  payload.Description,
		Status:       models.EventStatusDraft,
		ContactEmail: payload.ContactEmail,
	}

	var created *models.Event
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.Events.Create(ctx, event)
		if err != nil {
			return err
		}

		_, err = o.Events.AddEventMember(ctx, created.ID, ident.Sub.ID, models.EventMemberRoleOwner)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (o *Operations) Discontinue(ctx context.Context, eventID uuid.UUID) error {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return err
	}

	if event.Status != models.EventStatusActive {
		return errs.ErrEventNotActive
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.Events.Discontinue(ctx, eventID)
}

func (o *Operations) GetBySlug(ctx context.Context, slug string) (*models.Event, error) {
	return o.Events.GetBySlug(ctx, slug)
}

func (o *Operations) ListJoinedEvents(ctx context.Context) ([]models.Event, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	events, err := o.Events.ListJoined(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	return events, nil
}

func (o *Operations) ListEventMembers(ctx context.Context, eventID uuid.UUID) ([]models.EventMember, error) {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleStaff)
	if err != nil {
		return nil, err
	}

	members, err := o.Events.ListEventMembers(ctx, eventID)
	if err != nil {
		return nil, err
	}

	return members, nil
}

func (o *Operations) ListOwnedEvents(ctx context.Context) ([]models.Event, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	events, err := o.Events.ListOwned(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	return events, nil
}

func (o *Operations) ListPublic(ctx context.Context) ([]models.Event, error) {
	events, err := o.Events.ListPublic(ctx)
	if err != nil {
		return nil, err
	}

	return events, nil
}

// Patch updates the event's details. An optional field the payload leaves out
// keeps its value, and one sent as null is cleared.
func (o *Operations) Patch(ctx context.Context, payload models.PatchEventInput) (*models.Event, error) {
	existing, err := o.Events.GetByID(ctx, payload.EventID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Event(ctx, existing.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	event := &models.Event{
		FullName:     payload.FullName,
		Acronym:      payload.Acronym.Or(existing.Acronym),
		Slug:         payload.Slug,
		Description:  payload.Description.Or(existing.Description),
		LogoURL:      payload.LogoURL.Or(existing.LogoURL),
		BannerURL:    payload.BannerURL.Or(existing.BannerURL),
		ContactEmail: payload.ContactEmail.Or(existing.ContactEmail),
	}

	return o.Events.Patch(ctx, payload.EventID, event)
}

func (o *Operations) Publish(ctx context.Context, eventID uuid.UUID) error {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return err
	}

	if event.Status != models.EventStatusDraft {
		return errs.ErrEventNotDraft
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.Events.Publish(ctx, eventID)
}

// RemoveEventMember is the removeEventMember route: it removes userID from
// the event and revokes their staff badges.
func (o *Operations) RemoveEventMember(ctx context.Context, eventID, userID uuid.UUID) error {
	event, err := o.Events.GetByID(ctx, eventID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	if userID == event.OwnerID {
		return errs.ErrRemoveEventOwner
	}

	// only an owner removes another owner; removing someone who isn't a
	// member stays a no-op
	role, err := o.Events.GetRole(ctx, userID, event.ID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil && role == models.EventMemberRoleOwner {
		_, err = o.Authz.Event(ctx, event.ID, models.EventMemberRoleOwner)
		if err != nil {
			return err
		}
	}

	err = o.Events.RemoveEventMember(ctx, eventID, userID)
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

// DiscontinueEvent is the discontinueEvent route: Discontinue, then a purge
// of the event and the public list.
func (o *Operations) DiscontinueEvent(ctx context.Context, eventID uuid.UUID) error {
	err := o.Discontinue(ctx, eventID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Event(eventID), cachetags.Events)
	return nil
}

// GetEventBySlug is the getEventBySlug route: GetBySlug, tagged with the
// event.
func (o *Operations) GetEventBySlug(ctx context.Context, eventSlug string) (*models.Event, error) {
	event, err := o.GetBySlug(ctx, eventSlug)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Event(event.ID))
	return event, nil
}

// ListPublicEvents is the listPublicEvents route: ListPublic, tagged with the
// public list.
func (o *Operations) ListPublicEvents(ctx context.Context) ([]models.Event, error) {
	events, err := o.ListPublic(ctx)
	if err != nil {
		return nil, err
	}
	httpcache.Tag(ctx, cachetags.Events)
	return events, nil
}

// PatchEvent is the patchEvent route: Patch, then a purge of the event and
// the public list.
func (o *Operations) PatchEvent(ctx context.Context, payload models.PatchEventInput) (*models.Event, error) {
	event, err := o.Patch(ctx, payload)
	if err != nil {
		return nil, err
	}
	httpcache.Purge(ctx, cachetags.Event(event.ID), cachetags.Events)
	return event, nil
}

// PublishEvent is the publishEvent route: Publish, then a purge of the event
// and the public list.
func (o *Operations) PublishEvent(ctx context.Context, eventID uuid.UUID) error {
	err := o.Publish(ctx, eventID)
	if err != nil {
		return err
	}
	httpcache.Purge(ctx, cachetags.Event(eventID), cachetags.Events)
	return nil
}
