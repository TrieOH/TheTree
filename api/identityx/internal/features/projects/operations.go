// Package projects is the projects feature: its repo, handlers and
// operations. Build wires it.
package projects

import (
	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/domains"
	"IdentityX/internal/keys"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	// Keys owns the Key-lifecycle: project creation crosses its Ensure
	// seam so every project ships with signing and encryption keys.
	Keys     *keys.Manager
	Projects ports.ProjectRepo
	Actors   ports.ActorRepo
	Authz    *authz.Service
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
	// Domains and DNS verify the project's domain.
	Domains ports.ProjectDomainRepo
	DNS     domains.Resolver
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) AddProjectMember(ctx context.Context, payload models.AddProjectMemberInput) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	actor, err := o.Actors.GetByEmail(ctx, payload.ActorEmail, nil)
	if err != nil {
		return err
	}

	if ident.Sub.ID == actor.ID {
		return errs.ErrAddSelfToProject
	}

	project, err := o.Projects.GetByID(ctx, payload.ProjectID)
	if err != nil {
		return err
	}

	if actor.ID == project.OwnerID {
		return errs.ErrAddOwnerToProject
	}

	// Granting owner takes an owner; admins grant member and admin.
	minRole := models.ProjectRoleAdmin
	if payload.Role == models.ProjectRoleOwner {
		minRole = models.ProjectRoleOwner
	}
	err = o.Authz.CheckProject(ctx, payload.ProjectID, minRole)
	if err != nil {
		return err
	}

	_, err = o.Actors.GetByID(ctx, actor.ID)
	if err != nil {
		return err
	}

	_, err = o.Projects.GetMember(ctx, actor.ID, project.ID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err == nil {
		return errs.ErrAlreadyProjectMember
	}

	return o.Projects.AddMember(ctx, models.ProjectMember{
		ProjectID: payload.ProjectID,
		ActorID:   actor.ID,
		Role:      payload.Role,
		Metadata:  json.RawMessage("{}"),
	})
}

func (o *Operations) CreateProject(ctx context.Context, in models.CreateProjectInput) (*models.Project, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	domain, token, err := domains.Register(in.Domain)
	if err != nil {
		return nil, err
	}

	project := &models.Project{
		OwnerID:     ident.Sub.ID,
		Name:        in.Name,
		BrandSlug:   in.BrandSlug,
		Domain:      domain,
		DomainToken: token,
		Metadata:    json.RawMessage("{}"),
	}
	err = validator.Validate(project)
	if err != nil {
		return nil, err
	}

	var created *models.Project
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = o.Projects.Create(ctx, *project)
		if err != nil {
			return err
		}

		// The Key-lifecycle module provisions the project's signing and
		// encryption keys inside the same tx; an org-created project (the
		// organizations feature) crosses the same seam, so every project
		// ships with keys regardless of which path created it.
		err = o.Keys.Ensure(ctx, &created.ID)
		if err != nil {
			return err
		}

		return o.Projects.AddMember(ctx, models.ProjectMember{
			ProjectID: created.ID,
			ActorID:   ident.Sub.ID,
			Role:      models.ProjectRoleOwner,
			Metadata:  json.RawMessage("{}"),
		})
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (o *Operations) ListProjects(ctx context.Context) ([]models.Project, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	ownProjects, err := o.Projects.ListOwned(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	joinedProjects, err := o.Projects.ListJoined(ctx, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	return append(ownProjects, joinedProjects...), nil
}

func (o *Operations) ListProjectMembers(ctx context.Context, projectID uuid.UUID) (members []models.ProjectMember, err error) {
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}

	members, err = o.Projects.ListMembers(ctx, projectID)
	if err != nil {
		return nil, err
	}

	return members, nil
}

func (o *Operations) RemoveProjectMember(ctx context.Context, payload models.RemoveProjectMemberInput) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	actor, err := o.Actors.GetByEmail(ctx, payload.ActorEmail, nil)
	if err != nil {
		return err
	}

	if ident.Sub.ID == actor.ID {
		return errs.ErrRemoveSelfFromProject
	}

	project, err := o.Projects.GetByID(ctx, payload.ProjectID)
	if err != nil {
		return err
	}
	if actor.ID == project.OwnerID {
		return errs.ErrRemoveProjectOwner
	}

	err = o.Authz.CheckProject(ctx, payload.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}

	member, err := o.Projects.GetMember(ctx, actor.ID, project.ID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err != nil {
		return errs.ErrNotProjectMember
	}

	// Removing an admin or an owner takes an owner.
	if member.Role != models.ProjectRoleMember {
		err = o.Authz.CheckProject(ctx, payload.ProjectID, models.ProjectRoleOwner)
		if err != nil {
			return err
		}
	}

	return o.Projects.RemoveMember(ctx, actor.ID, payload.ProjectID)
}
