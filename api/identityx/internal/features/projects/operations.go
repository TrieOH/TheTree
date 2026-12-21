// Package projects is the projects feature: its repo, handlers and
// operations. Build wires it.
package projects

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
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

	libauthz "github.com/TrieOH/ts/kit/authz"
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
	Audit  *audit.Log
	// Tx opens the transactions multi-step writes run in; threaded
	// from boot, no package-level runner.
	Tx database.TxRunner
	// Domains and DNS verify the project's domain.
	Domains ports.ProjectDomainRepo
	DNS     domains.Resolver
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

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

		err = o.Audit.Record(ctx, audit.Event{
			Action: models.AuditProjectCreated,
			Target: &created.ID,
			After: audit.Fields{
				"name": created.Name, "brand_slug": created.BrandSlug,
				"domain": created.Domain, "owner_id": created.OwnerID,
			},
		})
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
	before, err := o.Projects.GetByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	updated, err := o.Projects.Update(ctx, in)
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit.Event{
		Action: models.AuditProjectUpdated,
		Target: &updated.ID,
		Before: audit.Fields{"name": before.Name, "logo_url": before.LogoURL},
		After:  audit.Fields{"name": updated.Name, "logo_url": updated.LogoURL},
	})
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
			Email:     m.Email,
			Handle:    m.Handle,
			PfpURL:    m.PfpURL,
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

	return o.removeMember(ctx, models.AuditProjectMemberRemoved, member)
}

// removeMember takes the member's role away and records it, together.
func (o *Operations) removeMember(ctx context.Context, action models.AuditAction, member *models.ProjectMember) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Projects.RemoveMember(ctx, member.ActorID, member.ProjectID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action:    action,
			Target:    &member.ActorID,
			ProjectID: &member.ProjectID,
			Before:    audit.Fields{"role": member.Role},
		})
	})
}

func validateProjectRole(role models.ProjectRole) error {
	switch role {
	case models.ProjectRoleMember, models.ProjectRoleAdmin, models.ProjectRoleOwner:
		return nil
	default:
		return errs.ErrInvalidProjectRole
	}
}

func (o *Operations) UpdateProjectMemberRole(ctx context.Context, in models.UpdateProjectMemberRoleInput) (*models.ProjectMember, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	err = o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	err = validateProjectRole(in.Role)
	if err != nil {
		return nil, err
	}

	if ident.Sub.ID == in.ActorID {
		return nil, errs.ErrCannotChangeOwnRole
	}

	project, err := o.Projects.GetByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	if in.ActorID == project.OwnerID {
		return nil, errs.ErrCannotDemoteProjectOwner
	}

	member, err := o.Projects.GetMember(ctx, in.ActorID, in.ProjectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	if err != nil {
		return nil, errs.ErrNotProjectMember
	}

	if in.Role == models.ProjectRoleOwner || member.Role == models.ProjectRoleOwner {
		err = o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleOwner)
		if err != nil {
			return nil, err
		}
	}

	var updated *models.ProjectMember
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		updated, err = o.Projects.UpdateMemberRole(ctx, in.ActorID, in.ProjectID, in.Role)
		if err != nil || in.Role == member.Role {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action:    models.AuditProjectMemberRoleChanged,
			Target:    &in.ActorID,
			ProjectID: &in.ProjectID,
			Before:    audit.Fields{"role": member.Role},
			After:     audit.Fields{"role": in.Role},
		})
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (o *Operations) LeaveProject(ctx context.Context, projectID uuid.UUID) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return err
	}

	project, err := o.Projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	if ident.Sub.ID == project.OwnerID {
		return errs.ErrOwnerCannotLeaveProject
	}

	member, err := o.Projects.GetMember(ctx, ident.Sub.ID, projectID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		return err
	}
	if err != nil {
		return errs.ErrNotDirectProjectMember
	}

	return o.removeMember(ctx, models.AuditProjectMemberLeft, member)
}

func (o *Operations) TransferProject(ctx context.Context, in models.TransferProjectInput) (*models.Project, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	hasTargetOrg := in.TargetOrganizationID != nil
	hasTargetActor := in.TargetActorID != nil
	if hasTargetOrg == hasTargetActor {
		return nil, errs.ErrInvalidTransferTarget
	}

	err = o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleOwner)
	if err != nil {
		return nil, err
	}

	project, err := o.Projects.GetByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	if ident.Sub.ID != project.OwnerID {
		return nil, libauthz.ErrInsufficientRole
	}
	if project.OrganizationID != nil {
		oldOrg, err := o.Orgs.GetByID(ctx, *project.OrganizationID)
		if err != nil {
			return nil, err
		}
		if ident.Sub.ID != oldOrg.OwnerID {
			return nil, libauthz.ErrInsufficientRole
		}
	}

	if hasTargetOrg {
		return o.transferProjectToOrg(ctx, project, *in.TargetOrganizationID)
	}
	return o.transferProjectToActor(ctx, project, *in.TargetActorID)
}

// recordTransfer records the project's new owner. The entry belongs to the
// organization the project leaves, if any; the one it joins sees it as part
// of the project.
func (o *Operations) recordTransfer(ctx context.Context, before, after *models.Project) error {
	return o.Audit.Record(ctx, audit.Event{
		Action:         models.AuditProjectTransferred,
		Target:         &before.ID,
		OrganizationID: before.OrganizationID,
		Before:         audit.Fields{"owner_id": before.OwnerID, "organization_id": before.OrganizationID},
		After:          audit.Fields{"owner_id": after.OwnerID, "organization_id": after.OrganizationID},
	})
}

func (o *Operations) transferProjectToOrg(ctx context.Context, project *models.Project, targetOrgID uuid.UUID) (*models.Project, error) {
	if project.OrganizationID != nil && *project.OrganizationID == targetOrgID {
		return nil, errs.ErrInvalidTransferTarget
	}

	err := o.Authz.CheckOrg(ctx, targetOrgID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	targetOrg, err := o.Orgs.GetByID(ctx, targetOrgID)
	if err != nil {
		return nil, err
	}

	var updated *models.Project
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		updated, err = o.Projects.Transfer(ctx, project.ID, &targetOrgID, targetOrg.OwnerID)
		if err != nil {
			return err
		}
		err = o.Projects.RemoveMembersInOrganization(ctx, project.ID, targetOrgID)
		if err != nil {
			return err
		}
		return o.recordTransfer(ctx, project, updated)
	})
	if err != nil {
		return nil, err
	}

	if project.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*project.OrganizationID))
	}
	httpcache.Purge(ctx, cachetags.Org(targetOrgID))
	return updated, nil
}

func (o *Operations) transferProjectToActor(ctx context.Context, project *models.Project, targetActorID uuid.UUID) (*models.Project, error) {
	if project.OrganizationID == nil && project.OwnerID == targetActorID {
		return nil, errs.ErrCannotTransferToSelf
	}

	targetActor, err := o.Actors.GetByID(ctx, targetActorID)
	if err != nil {
		return nil, err
	}
	if targetActor.ProjectID != nil || targetActor.Type != models.HumanActorType || targetActor.DeletedAt != nil {
		return nil, errs.ErrInvalidTransferTarget
	}

	var updated *models.Project
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		updated, err = o.Projects.Transfer(ctx, project.ID, nil, targetActorID)
		if err != nil {
			return err
		}
		err = o.Projects.UpsertMemberRole(ctx, models.ProjectMember{
			ProjectID: project.ID,
			ActorID:   targetActorID,
			Role:      models.ProjectRoleOwner,
			Metadata:  json.RawMessage("{}"),
		})
		if err != nil {
			return err
		}
		if project.OrganizationID == nil && project.OwnerID != targetActorID {
			_, err = o.Projects.UpdateMemberRole(ctx, project.OwnerID, project.ID, models.ProjectRoleAdmin)
			if err != nil && !errors.Is(err, database.ErrNotFound) {
				return err
			}
		}
		return o.recordTransfer(ctx, project, updated)
	})
	if err != nil {
		return nil, err
	}

	if project.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*project.OrganizationID))
	}
	return updated, nil
}

func (o *Operations) DeleteProject(ctx context.Context, projectID uuid.UUID) error {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleOwner)
	if err != nil {
		return err
	}

	project, err := o.Projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	if ident.Sub.ID != project.OwnerID {
		return libauthz.ErrInsufficientRole
	}

	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Projects.SoftDelete(ctx, projectID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: models.AuditProjectDeleted,
			Target: &project.ID,
			Before: audit.Fields{"name": project.Name, "brand_slug": project.BrandSlug, "owner_id": project.OwnerID},
		})
	})
	if err != nil {
		return err
	}

	if project.OrganizationID != nil {
		httpcache.Purge(ctx, cachetags.Org(*project.OrganizationID))
	}
	return nil
}
