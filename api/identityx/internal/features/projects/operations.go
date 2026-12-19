// Package projects is the projects feature: its repo, handlers and
// operations. Build wires it.
package projects

import (
	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/domains"
	"IdentityX/internal/keys"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpcache"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	// Keys owns the Key-lifecycle: project creation crosses its Ensure
	// seam so every project ships with signing and encryption keys.
	Keys     *keys.Manager
	Projects ports.ProjectRepo
	// Orgs answers for a project inside an organization: who owns it,
	// and who is a member of it through the organization.
	Orgs   ports.OrganizationRepo
	Actors ports.ActorRepo
	Authz  *authz.Service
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

	inOrg, err := o.inProjectOrg(ctx, project, actor.ID)
	if err != nil {
		return err
	}
	if inOrg {
		return errs.ErrOrgMemberAlreadyInProject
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

	// A project inside an organization belongs to the organization's
	// owner, and takes an admin of it to create.
	ownerID := ident.Sub.ID
	if in.OrganizationID != nil {
		err = o.Authz.CheckOrg(ctx, *in.OrganizationID, models.OrganizationRoleAdmin)
		if err != nil {
			return nil, err
		}
		org, err := o.Orgs.GetByID(ctx, *in.OrganizationID)
		if err != nil {
			return nil, err
		}
		ownerID = org.OwnerID
	}

	domain, token, err := domains.Register(in.Domain)
	if err != nil {
		return nil, err
	}

	project := &models.Project{
		OrganizationID: in.OrganizationID,
		OwnerID:        ownerID,
		Name:           in.Name,
		LogoURL:        in.LogoURL,
		BrandSlug:      in.BrandSlug,
		Domain:         domain,
		DomainToken:    token,
		Metadata:       json.RawMessage("{}"),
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
		// encryption keys inside the same tx, so every project ships with
		// keys.
		err = o.Keys.Ensure(ctx, &created.ID)
		if err != nil {
			return err
		}

		// An organization's members reach its projects through their
		// organization role, so only a project of one's own gets a row.
		if created.OrganizationID != nil {
			return nil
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
	if created.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*created.OrganizationID))
	}
	return created, nil
}

func (o *Operations) GetProject(ctx context.Context, projectID uuid.UUID) (*models.Project, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}
	return o.Projects.GetByID(ctx, projectID)
}

func (o *Operations) UpdateProject(ctx context.Context, in models.UpdateProjectInput) (*models.Project, error) {
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	updated, err := o.Projects.Update(ctx, in)
	if err != nil {
		return nil, err
	}
	if updated.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*updated.OrganizationID))
	}
	return updated, nil
}

// ListProjects lists an organization's projects when organizationID is
// set, and otherwise the caller's own projects and those they joined.
func (o *Operations) ListProjects(ctx context.Context, organizationID *uuid.UUID) ([]models.Project, error) {
	if organizationID != nil {
		err := o.Authz.CheckOrg(ctx, *organizationID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return o.Projects.ListByOrganization(ctx, *organizationID)
	}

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

	project, err := o.Projects.GetByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if project.OrganizationID == nil {
		return members, nil
	}

	orgMembers, err := o.Orgs.ListMembers(ctx, *project.OrganizationID)
	if err != nil {
		return nil, err
	}
	direct := make(map[uuid.UUID]bool, len(members))
	for _, m := range members {
		direct[m.ActorID] = true
	}
	for _, m := range orgMembers {
		// A direct row wins: it's the role the access check uses.
		if direct[m.ActorID] {
			continue
		}
		members = append(members, models.ProjectMember{
			ProjectID: projectID,
			ActorID:   m.ActorID,
			Role:      models.ProjectRole(m.Role),
			Metadata:  json.RawMessage("{}"),
			JoinedAt:  m.JoinedAt,
			Inherited: true,
		})
	}

	return members, nil
}

// inProjectOrg reports whether the actor is a member of the project's
// organization, and so already a member of the project through it.
func (o *Operations) inProjectOrg(ctx context.Context, project *models.Project, actorID uuid.UUID) (bool, error) {
	if project.OrganizationID == nil {
		return false, nil
	}
	_, err := o.Orgs.GetMember(ctx, actorID, *project.OrganizationID)
	if errors.Is(err, database.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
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
		// An organization member has no row here to remove: their
		// membership is the organization's.
		inOrg, err := o.inProjectOrg(ctx, project, actor.ID)
		if err != nil {
			return err
		}
		if inOrg {
			return errs.ErrRemoveOrgMemberFromProject
		}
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
