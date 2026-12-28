package actors

import (
	"context"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/rules/authz"
	"IdentityX/internal/rules/signin"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/xslices"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	// SignIn refuses the email of a banned person. Nil lets everybody through.
	SignIn *signin.Rules
	// Verification refuses one person too many in a project that isn't
	// verified. Nil lets everybody in.
	Verification *verification.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// checkReader gates reads of the project's actors to its members, and to its
// own services and machines. A person of the project is one of its end users
// and never sees the others, with an API key or without. A platform-level
// client passes only as a member. Never public.
func (o *Operations) checkReader(ctx context.Context, projectID uuid.UUID) error {
	_, err := o.Authz.CheckProjectBackend(ctx, projectID, models.ProjectRoleMember)
	return err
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
		err = o.SignIn.CheckEmail(ctx, payload.ProjectID, string(*payload.Email))
		if err != nil {
			return nil, err
		}
	}

	created, place, err := o.register(ctx, db.RegisterActorParams{
		ProjectID:  payload.ProjectID,
		AuthMethod: payload.AuthMethod,
		Email:      (*string)(payload.Email),
		Type:       payload.Type,
		VerifiedAt: new(time.Now()),
	})
	if err != nil {
		return nil, err
	}
	place.Taken(ctx)
	o.Audit.Observe(ctx, audit_log.Event{
		Action:    models.AuditUserCreated,
		Target:    &created.ID,
		ProjectID: created.ProjectID,
		After:     audit_log.Fields{"type": created.Type, "method": created.AuthMethod},
	})
	return created, nil
}

// register creates the account. A person takes one of the project's places;
// services and machines don't.
func (o *Operations) register(ctx context.Context, actor db.RegisterActorParams) (created *models.Actor, place verification.Place, err error) {
	if actor.Type != models.HumanActorType {
		created, err = o.DB.RegisterActor(ctx, actor)
		return created, place, err
	}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		var err error
		place, err = o.Verification.Take(ctx, actor.ProjectID)
		if err != nil {
			return err
		}
		created, err = o.DB.RegisterActor(ctx, actor)
		return err
	})
	return created, place, err
}

func (o *Operations) GetActorByEmail(ctx context.Context, actorEmail string, projectID uuid.UUID) (*models.Actor, error) {
	err := o.checkReader(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return o.DB.GetActorByEmail(ctx, db.GetActorByEmailParams{Email: actorEmail, ProjectID: &projectID})
}

func (o *Operations) GetActor(ctx context.Context, caller *models.Identity, actorID, projectID uuid.UUID) (*models.Actor, error) {
	// An end user may read their own actor; everything else needs read access.
	if caller.Sub.ID != actorID {
		err := o.checkReader(ctx, projectID)
		if err != nil {
			return nil, err
		}
	}

	return o.DB.GetProjectActor(ctx, db.GetProjectActorParams{ID: actorID, ProjectID: &projectID})
}

func (o *Operations) ListActors(ctx context.Context, projectID uuid.UUID) ([]models.Actor, error) {
	err := o.checkReader(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return o.DB.ListActorsFromProject(ctx, &projectID)
}

// BatchGetActors reads up to 200 project-scoped actors in a single query.
// Actors outside the project or missing are simply omitted.
func (o *Operations) BatchGetActors(ctx context.Context, projectID uuid.UUID, actorIDs []uuid.UUID) ([]models.Actor, error) {
	err := o.checkReader(ctx, projectID)
	if err != nil {
		return nil, err
	}

	if len(actorIDs) == 0 {
		return []models.Actor{}, nil
	}
	return o.DB.ListActorsByIDsFromProject(ctx, db.ListActorsByIDsFromProjectParams{ProjectID: &projectID, ActorIds: xslices.Unique(actorIDs, 200)})
}

// GetMyDataExport assembles the LGPD personal data export for the
// authenticated human actor (platform or project-scoped). Sensitive
// credentials (password hashes, OAuth tokens) are never included.
func (o *Operations) GetMyDataExport(ctx context.Context, caller *models.Identity) (*models.AccountDataExport, error) {
	if caller.Sub.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}

	actor, err := o.DB.GetActorByID(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	if actor.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}

	profile, err := o.DB.GetActorProfile(ctx, &actor.ID)
	if err != nil {
		return nil, err
	}

	extIdentities, err := o.DB.ListExportExternalIdentitiesByActorID(ctx, actor.ID)
	if err != nil {
		return nil, err
	}

	orgs := []models.ExportedOrganizationMembership{}
	projs := []models.ExportedProjectMembership{}
	if actor.ProjectID == nil {
		orgs, err = o.DB.ListExportOrganizationsByActorID(ctx, actor.ID)
		if err != nil {
			return nil, err
		}
		projs, err = o.DB.ListExportProjectsByActorID(ctx, actor.ID)
		if err != nil {
			return nil, err
		}
	}

	legalAcceptances, err := o.DB.ListExportLegalAcceptancesByActorID(ctx, actor.ID)
	if err != nil {
		return nil, err
	}

	notifs, err := o.DB.ListExportNotificationsByActorID(ctx, actor.ID)
	if err != nil {
		return nil, err
	}

	auditLog, err := o.DB.ExportUserAuditEntries(ctx, actor.ID)
	if err != nil {
		return nil, err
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
