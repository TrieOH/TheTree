package projects

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/domains"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/features/verification"
	"IdentityX/internal/keys"
	"IdentityX/internal/members"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"encoding/json"
	"lib/crypto"
	"uuid"

	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	Keys  *keys.Manager
	DB    *sqlc.DB
	Authz *authz.Service
	Audit *audit.Log
	// Legal says whether a project's owner has accepted the project
	// agreement, and records that they did.
	Legal *legal_documents.Operations
	// Transfers moves a project to another owner.
	Transfers *transfers.Operations
	// Vault seals the tax id of whoever answers for a project.
	Vault *crypto.Vault
	DNS   domains.Resolver
	// Verification hears of every change to what a project is verified by.
	Verification *verification.Operations
	// APIKeys forgets the keys that go with a removed member or a deleted
	// project.
	APIKeys *api_keys.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) members() *members.Service { return members.New(o.DB, o.Authz, o.Audit) }

func (o *Operations) CreateProject(ctx context.Context, caller *models.Identity, in models.CreateProjectInput) (*models.Project, error) {
	// A project inside an organization belongs to the organization's
	// owner, and takes an admin of it to create.
	ownerID := caller.Sub.ID
	if in.OrganizationID != nil {
		err := o.Authz.CheckOrg(ctx, *in.OrganizationID, models.OrganizationRoleAdmin)
		if err != nil {
			return nil, err
		}
		org, err := o.DB.GetOrganizationByID(ctx, *in.OrganizationID)
		if err != nil {
			return nil, err
		}
		ownerID = org.OwnerID
		err = o.Transfers.CheckNewOwner(ctx, ownerID)
		if err != nil {
			return nil, err
		}
	}

	domain, token, err := domains.Register(in.Domain)
	if err != nil {
		return nil, err
	}
	details, err := o.checkDetails(in)
	if err != nil {
		return nil, err
	}
	consent, err := o.checkAgreement(ctx, ownerID, in.AgreementVersion, in.AgreementLanguage)
	if err != nil {
		return nil, err
	}

	project := &models.Project{
		OrganizationID: in.OrganizationID,
		OwnerID:        ownerID,
		Name:           in.Name,
		Description:    details.description,
		SupportEmail:   details.supportEmail,
		LogoURL:        (*string)(in.LogoURL),
		BrandSlug:      string(in.BrandSlug),
		Domain:         domain,
		DomainToken:    token,
		Metadata:       json.RawMessage("{}"),
	}
	err = validator.Validate(project)
	if err != nil {
		return nil, err
	}

	event := audit.Event{Action: models.AuditProjectCreated}
	var created *models.Project
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		created, err = o.DB.CreateProject(ctx, sqlc.CreateProjectParams{
			OrganizationID: project.OrganizationID,
			OwnerID:        &project.OwnerID,
			Name:           project.Name,
			Description:    project.Description,
			SupportEmail:   project.SupportEmail,
			LogoUrl:        project.LogoURL,
			Domain:         project.Domain,
			DomainToken:    project.DomainToken,
			BrandSlug:      project.BrandSlug,
			Metadata:       project.Metadata,
		})
		if err != nil {
			return err
		}

		err = o.Keys.Ensure(ctx, &created.ID)
		if err != nil {
			return err
		}

		event.Target, event.After = &created.ID, audit.Fields{
			"name": created.Name, "brand_slug": created.BrandSlug,
			"domain": created.Domain, "owner_id": created.OwnerID,
		}
		if in.AgreementVersion != nil {
			event.After["agreement_version"] = *in.AgreementVersion
		}
		err = o.keepDetails(ctx, created, details, consent)
		if err != nil {
			return err
		}

		// An organization's members reach its projects through their
		// organization role, so only a project of one's own gets a row.
		if created.OrganizationID != nil {
			return nil
		}
		return o.DB.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
			ProjectID: created.ID,
			ActorID:   caller.Sub.ID,
			Role:      models.ProjectRoleOwner,
			Metadata:  json.RawMessage("{}"),
		})
	})
	if err != nil {
		return nil, err
	}
	consent.observe(ctx, o.Legal)
	purgePublic(ctx, created)
	return created, nil
}

func (o *Operations) GetProject(ctx context.Context, projectID uuid.UUID) (*models.Project, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.GetProjectByID(ctx, projectID)
}

func (o *Operations) UpdateProject(ctx context.Context, in models.UpdateProjectInput) (*models.Project, error) {
	err := o.Authz.CheckProject(ctx, in.ProjectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	before, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	err = o.checkUpdate(ctx, before, &in)
	if err != nil {
		return nil, err
	}
	updated, err := o.DB.UpdateProject(ctx, sqlc.UpdateProjectParams{
		ID:            in.ProjectID,
		Name:          in.Name,
		LogoUrl:       (*string)(in.LogoURL),
		Description:   in.Description,
		SupportEmail:  in.SupportEmail,
		ShowOnProfile: in.ShowOnProfile,
	})
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit.Event{
		Action: models.AuditProjectUpdated,
		Target: &updated.ID,
		Before: publicFields(before),
		After:  publicFields(updated),
	})
	purgePublic(ctx, updated)
	if in.SupportEmail != nil {
		o.Verification.Refresh(ctx, updated.ID)
	}
	return updated, nil
}

func (o *Operations) ListProjects(ctx context.Context, caller *models.Identity, organizationID *uuid.UUID) ([]models.Project, error) {
	if organizationID != nil {
		err := o.Authz.CheckOrg(ctx, *organizationID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return o.DB.ListProjectsByOrganizationID(ctx, organizationID)
	}

	ownProjects, err := o.DB.ListOwnedProjects(ctx, &caller.Sub.ID)
	if err != nil {
		return nil, err
	}

	joinedProjects, err := o.DB.ListJoinedProjects(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}

	return append(ownProjects, joinedProjects...), nil
}

func (o *Operations) ListProjectMembers(ctx context.Context, projectID uuid.UUID) ([]models.ProjectMember, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}

	members, err := o.DB.ListProjectMembers(ctx, projectID)
	if err != nil {
		return nil, err
	}

	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if project.OrganizationID == nil {
		return members, nil
	}

	orgMembers, err := o.DB.ListOrganizationMembers(ctx, *project.OrganizationID)
	if err != nil {
		return nil, err
	}
	direct := make(map[uuid.UUID]int, len(members))
	for i, m := range members {
		direct[m.ActorID] = i
	}
	for _, m := range orgMembers {
		if i, ok := direct[m.ActorID]; ok {
			members[i].Role = authz.HigherRole(&members[i].Role, m.Role)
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

func (o *Operations) RemoveProjectMember(ctx context.Context, caller *models.Identity, in models.RemoveProjectMemberInput) error {
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return err
	}
	m := o.members()
	revokeKeys := in.RevokeAPIKeys != nil && *in.RevokeAPIKeys
	err = members.Remove(ctx, m, caller, m.Project(project), string(in.ActorEmail), revokeKeys)
	if err == nil && revokeKeys {
		o.APIKeys.Forget()
	}
	return err
}

func (o *Operations) UpdateProjectMemberRole(ctx context.Context, caller *models.Identity, in models.UpdateProjectMemberRoleInput) (*models.ProjectMember, error) {
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	m := o.members()
	return members.ChangeRole(ctx, m, caller, m.Project(project), in.ActorID, in.Role)
}

func (o *Operations) LeaveProject(ctx context.Context, caller *models.Identity, projectID uuid.UUID) error {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	m := o.members()
	return members.Leave(ctx, m, caller, m.Project(project))
}

// ownedBy gives the project to its main owner, and refuses anybody else.
func (o *Operations) ownedBy(ctx context.Context, caller *models.Identity, projectID uuid.UUID) (*models.Project, error) {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return project, members.CheckMainOwner(ctx, caller, o.members().Project(project))
}

// TransferProject moves the project, or offers it to its new owner when they
// have the project agreement to accept.
func (o *Operations) TransferProject(ctx context.Context, caller *models.Identity, in models.TransferProjectInput) (*models.TransferredProject, error) {
	hasTargetOrg := in.TargetOrganizationID != nil
	hasTargetActor := in.TargetActorID != nil
	if hasTargetOrg == hasTargetActor {
		return nil, errs.ErrInvalidTransferTarget
	}

	project, err := o.ownedBy(ctx, caller, in.ProjectID)
	if err != nil {
		return nil, err
	}

	newOwnerID := in.TargetActorID
	if hasTargetOrg {
		newOwnerID, err = o.checkTargetOrg(ctx, project, *in.TargetOrganizationID)
	} else {
		err = o.checkTargetActor(ctx, project, *in.TargetActorID)
	}
	if err != nil {
		return nil, err
	}
	return o.Transfers.StartProject(ctx, project, in.TargetOrganizationID, *newOwnerID)
}

// checkTargetOrg returns the owner of the organization the project goes to.
func (o *Operations) checkTargetOrg(ctx context.Context, project *models.Project, targetOrgID uuid.UUID) (*uuid.UUID, error) {
	if project.OrganizationID != nil && *project.OrganizationID == targetOrgID {
		return nil, errs.ErrInvalidTransferTarget
	}
	err := o.Authz.CheckOrg(ctx, targetOrgID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	targetOrg, err := o.DB.GetOrganizationByID(ctx, targetOrgID)
	if err != nil {
		return nil, err
	}
	return &targetOrg.OwnerID, nil
}

func (o *Operations) checkTargetActor(ctx context.Context, project *models.Project, targetActorID uuid.UUID) error {
	if project.OrganizationID == nil && project.OwnerID == targetActorID {
		return errs.ErrCannotTransferToSelf
	}
	targetActor, err := o.DB.GetActorByID(ctx, targetActorID)
	if err != nil {
		return err
	}
	if targetActor.ProjectID != nil || targetActor.Type != models.HumanActorType || targetActor.DeletedAt != nil {
		return errs.ErrInvalidTransferTarget
	}
	return nil
}

func (o *Operations) DeleteProject(ctx context.Context, caller *models.Identity, projectID uuid.UUID) error {
	project, err := o.ownedBy(ctx, caller, projectID)
	if err != nil {
		return err
	}

	event := audit.Event{
		Action: models.AuditProjectDeleted,
		Target: &project.ID,
		Before: audit.Fields{"name": project.Name, "brand_slug": project.BrandSlug, "owner_id": project.OwnerID},
	}
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		err := o.DB.SoftDeleteProject(ctx, projectID)
		if err != nil {
			return err
		}
		return o.Transfers.CancelOf(ctx, &projectID, nil)
	})
	if err != nil {
		return err
	}

	o.APIKeys.Forget()
	purgePublic(ctx, project)
	return nil
}
