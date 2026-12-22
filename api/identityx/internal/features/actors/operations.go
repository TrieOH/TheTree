// Package actors is the actors feature: its repo, handlers and operations.
// Build wires it.
package actors

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/sessiongate"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"errors"
	"time"
	"uuid"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	Actors ports.ActorRepo
	Export ports.ActorExportRepo
	// AuditLog reads the caller's own entries for the data export; Audit
	// writes.
	AuditLog ports.AuditReader
	Profiles ports.ProfileRepo
	Projects ports.ProjectRepo
	Authz    *authz.Service
	Audit    *audit.Log
	// Gate refuses the email of a banned person, and one person too many in a
	// project that isn't verified. Nil lets everybody through.
	Gate *sessiongate.Gate
	Tx   database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// requireActorReadAccess gates reads of the project's actors to the
// project's own backends and to its members. A caller scoped to the project
// passes when it is a backend: an API key, or a service or machine actor.
// A human signed in to the project is one of its end users and never sees
// the others. A platform-level client (nil project_id) passes only as a
// member, never by virtue of being platform-level. Never public.
func (o *Operations) requireActorReadAccess(ctx context.Context, ident *models.Identity, projectID uuid.UUID) error {
	if ident.Sub.ProjectID != nil && *ident.Sub.ProjectID == projectID {
		if ident.Cred.Type == models.APIKeyCredentialType || ident.Sub.Type != models.HumanActorType {
			return nil
		}
		return libauthz.ErrInsufficientRole
	}
	return o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
}

func (o *Operations) CreateActor(ctx context.Context, payload models.CreateActorInput) (*models.Actor, error) {
	err := o.Authz.CheckProject(ctx, *payload.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	if payload.Type != models.HumanActorType && payload.AuthMethod == models.PasswordAuthMethod {
		return nil, errs.ErrPasswordOnlyForHumans
	}
	if payload.Type == models.HumanActorType && payload.Email != nil {
		err = o.Gate.CheckEmail(ctx, payload.ProjectID, *payload.Email)
		if err != nil {
			return nil, err
		}
	}

	actor := models.Actor{
		ProjectID:  payload.ProjectID,
		AuthMethod: payload.AuthMethod,
		VerifiedAt: new(time.Now()),
		Email:      payload.Email,
		Type:       payload.Type,
	}

	created, place, err := o.register(ctx, actor)
	if err != nil {
		return nil, err
	}
	place.Taken(ctx)
	o.Audit.Observe(ctx, audit.Event{
		Action:    models.AuditUserCreated,
		Target:    &created.ID,
		ProjectID: created.ProjectID,
		After:     audit.Fields{"type": created.Type, "method": created.AuthMethod},
	})
	return created, nil
}

// register creates the account. A person takes one of the project's places;
// services and machines don't.
func (o *Operations) register(ctx context.Context, actor models.Actor) (created *models.Actor, place sessiongate.Place, err error) {
	if actor.Type != models.HumanActorType {
		created, err = o.Actors.Register(ctx, actor)
		return created, place, err
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		place, err = o.Gate.TakePlace(ctx, actor.ProjectID)
		if err != nil {
			return err
		}
		created, err = o.Actors.Register(ctx, actor)
		return err
	})
	return created, place, err
}

func (o *Operations) GetActorByEmail(ctx context.Context, actorEmail string, projectID uuid.UUID) (*models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	err = o.requireActorReadAccess(ctx, ident, projectID)
	if err != nil {
		return nil, err
	}

	actor, err := o.Actors.GetByEmail(ctx, actorEmail, &projectID)
	if err != nil {
		return nil, err
	}

	return actor, nil
}

func (o *Operations) GetActor(ctx context.Context, actorID, projectID uuid.UUID) (*models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	// An end user may read their own actor; everything else needs read access.
	if ident.Sub.ID != actorID {
		err = o.requireActorReadAccess(ctx, ident, projectID)
		if err != nil {
			return nil, err
		}
	}

	actor, err := o.Actors.GetByID(ctx, actorID)
	if err != nil {
		return nil, err
	}

	if actor.ProjectID == nil || *actor.ProjectID != projectID {
		return nil, errs.ErrActorOutsideProject
	}

	return actor, nil
}

func (o *Operations) ListActors(ctx context.Context, projectID uuid.UUID) ([]models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	err = o.requireActorReadAccess(ctx, ident, projectID)
	if err != nil {
		return nil, err
	}

	return o.Actors.List(ctx, projectID)
}

// BatchGetActors reads up to 200 project-scoped actors in a single query.
// Actors outside the project or missing are simply omitted.
func (o *Operations) BatchGetActors(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID) ([]models.Actor, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	err = o.requireActorReadAccess(ctx, ident, projectID)
	if err != nil {
		return nil, err
	}

	if len(actorIDs) == 0 {
		return []models.Actor{}, nil
	}
	seen := make(map[uuid.UUID]struct{}, len(actorIDs))
	unique := make([]uuid.UUID, 0, len(actorIDs))
	for _, id := range actorIDs {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
		if len(unique) == 200 {
			break
		}
	}

	return o.Actors.ListByIDs(ctx, projectID, unique)
}

// GetMyDataExport assembles the LGPD personal data export for the
// authenticated human actor (platform or project-scoped). Sensitive
// credentials (password hashes, OAuth tokens) are never included.
func (o *Operations) GetMyDataExport(ctx context.Context) (*models.AccountDataExport, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if ident.Sub.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}

	actor, err := o.Actors.GetByID(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	if actor.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}

	profile, err := o.Profiles.Get(ctx, actor.ID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			profile = nil
		} else {
			return nil, err
		}
	}

	extIdentities, err := o.Export.ListExportExternalIdentities(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	if extIdentities == nil {
		extIdentities = []models.ExportedExternalIdentity{}
	}

	orgs := []models.ExportedOrganizationMembership{}
	projs := []models.ExportedProjectMembership{}
	if actor.ProjectID == nil {
		orgs, err = o.Export.ListExportOrganizations(ctx, actor.ID)
		if err != nil {
			return nil, err
		}
		if orgs == nil {
			orgs = []models.ExportedOrganizationMembership{}
		}
		projs, err = o.Export.ListExportProjects(ctx, actor.ID)
		if err != nil {
			return nil, err
		}
		if projs == nil {
			projs = []models.ExportedProjectMembership{}
		}
	}

	legalAcceptances, err := o.Export.ListExportLegalAcceptances(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	if legalAcceptances == nil {
		legalAcceptances = []models.ExportedLegalAcceptance{}
	}

	notifs, err := o.Export.ListExportNotifications(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	if notifs == nil {
		notifs = []models.ExportedNotification{}
	}

	auditLog, err := o.AuditLog.ExportUser(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	if auditLog == nil {
		auditLog = []models.AuditEntry{}
	}

	return &models.AccountDataExport{
		ExportedAt: time.Now().UTC(),
		Actor: models.ExportedActor{
			ID:            actor.ID,
			ProjectID:     actor.ProjectID,
			Email:         actor.Email,
			AuthMethod:    actor.AuthMethod,
			Type:          actor.Type,
			VerifiedAt:    actor.VerifiedAt,
			LastLoginAt:   actor.LastLoginAt,
			CreatedAt:     actor.CreatedAt,
			UpdatedAt:     actor.UpdatedAt,
			DeactivatedAt: actor.DeactivatedAt,
		},
		Profile:            profile,
		ExternalIdentities: extIdentities,
		Organizations:      orgs,
		Projects:           projs,
		LegalAcceptances:   legalAcceptances,
		Notifications:      notifs,
		AuditLog:           auditLog,
	}, nil
}
