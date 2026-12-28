// Package members is who belongs to an organization or a project: seeing them,
// removing them, changing their role and leaving. rules/members says who may.
package members

import (
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/features/audit_log"
	"IdentityX/internal/rules/authz"
	"IdentityX/internal/rules/members"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Rules *members.Rules
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) ([]models.OrganizationMember, error) {
	err := o.Authz.CheckOrg(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListOrganizationMembers(ctx, organizationID)
}

func (o *Operations) ListProjectMembers(ctx context.Context, projectID uuid.UUID) ([]models.ProjectMember, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleMember)
	if err != nil {
		return nil, err
	}

	list, err := o.DB.ListProjectMembers(ctx, projectID)
	if err != nil {
		return nil, err
	}

	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if project.OrganizationID == nil {
		return list, nil
	}

	orgMembers, err := o.DB.ListOrganizationMembers(ctx, *project.OrganizationID)
	if err != nil {
		return nil, err
	}
	direct := make(map[uuid.UUID]int, len(list))
	for i, m := range list {
		direct[m.ActorID] = i
	}
	for _, m := range orgMembers {
		if i, ok := direct[m.ActorID]; ok {
			list[i].Role = authz.HigherRole(&list[i].Role, m.Role)
			continue
		}
		list = append(list, models.ProjectMember{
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

	return list, nil
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, caller *models.Identity, in models.RemoveOrganizationMemberInput) error {
	return remove(ctx, o, caller, o.Rules.Org(in.OrganizationID), orgWrites(in.OrganizationID), string(in.ActorEmail), in.RevokeAPIKeys)
}

func (o *Operations) RemoveProjectMember(ctx context.Context, caller *models.Identity, in models.RemoveProjectMemberInput) error {
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return err
	}
	return remove(ctx, o, caller, o.Rules.Project(project), projectWrites(project.ID), string(in.ActorEmail), in.RevokeAPIKeys)
}

// remove takes somebody out, by email. With revokeKeys, the API keys they made
// for the services and machines there stop too.
func remove[P members.Place](ctx context.Context, o *Operations, caller *models.Identity, p P, w writes, email string, revokeKeys *bool) error {
	// First, so nobody outside learns who has an account, or who owns it.
	err := members.CheckAdmin(ctx, caller, p)
	if err != nil {
		return err
	}
	actor, err := o.DB.GetActorByEmail(ctx, db.GetActorByEmailParams{Email: email})
	if errors.Is(err, database.ErrNotFound) {
		// An email without an account is one of nobody here, and answers the
		// same.
		return members.NotMember(ctx, p, uuid.Nil())
	}
	if err != nil {
		return err
	}
	had, err := members.CheckRemove(ctx, caller, p, actor.ID)
	if err != nil {
		return err
	}
	event := w.event(w.removed, actor.ID)
	event.Before = audit_log.Fields{"role": had}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		if revokeKeys != nil && *revokeKeys {
			n, err := o.DB.RevokeApiKeysMadeBy(ctx, db.RevokeApiKeysMadeByParams{CreatedBy: &actor.ID, ProjectID: w.projectID, OrganizationID: w.orgID})
			if err != nil {
				return err
			}
			event.After = audit_log.Fields{"revoked_api_keys": n}
		}
		return w.drop(ctx, o.DB, actor.ID)
	})
}

func (o *Operations) LeaveOrganization(ctx context.Context, caller *models.Identity, organizationID uuid.UUID) error {
	return leave(ctx, o, caller, o.Rules.Org(organizationID), orgWrites(organizationID))
}

func (o *Operations) LeaveProject(ctx context.Context, caller *models.Identity, projectID uuid.UUID) error {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	return leave(ctx, o, caller, o.Rules.Project(project), projectWrites(project.ID))
}

// leave takes the caller out. The API keys they made keep working, so the
// owner is told of them.
func leave[P members.Place](ctx context.Context, o *Operations, caller *models.Identity, p P, w writes) error {
	had, err := members.CheckLeave(ctx, caller, p)
	if err != nil {
		return err
	}
	event := w.event(w.left, caller.Sub.ID)
	event.Before = audit_log.Fields{"role": had}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		err := TellOfKeysLeft(ctx, o.DB, caller.Sub.ID, w.projectID, w.orgID)
		if err != nil {
			return err
		}
		return w.drop(ctx, o.DB, caller.Sub.ID)
	})
}

func (o *Operations) UpdateOrganizationMemberRole(ctx context.Context, caller *models.Identity, in models.UpdateOrganizationMemberRoleInput) (*models.OrganizationMember, error) {
	to := models.ProjectRole(in.Role)
	had, err := members.CheckChangeRole(ctx, caller, o.Rules.Org(in.OrganizationID), in.ActorID, to)
	if err != nil {
		return nil, err
	}
	return changeRole(ctx, o, orgWrites(in.OrganizationID), in.ActorID, had, to, func(ctx context.Context) (*models.OrganizationMember, error) {
		return o.DB.UpdateOrganizationMemberRole(ctx, db.UpdateOrganizationMemberRoleParams{Role: in.Role, OrganizationID: in.OrganizationID, ActorID: in.ActorID})
	})
}

func (o *Operations) UpdateProjectMemberRole(ctx context.Context, caller *models.Identity, in models.UpdateProjectMemberRoleInput) (*models.ProjectMember, error) {
	project, err := o.DB.GetProjectByID(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	had, err := members.CheckChangeRole(ctx, caller, o.Rules.Project(project), in.ActorID, in.Role)
	if err != nil {
		return nil, err
	}
	return changeRole(ctx, o, projectWrites(project.ID), in.ActorID, had, in.Role, func(ctx context.Context) (*models.ProjectMember, error) {
		return o.DB.UpdateProjectMemberRole(ctx, db.UpdateProjectMemberRoleParams{Role: in.Role, ProjectID: project.ID, ActorID: in.ActorID})
	})
}

// changeRole writes the new role and records it. The same role again changes
// nothing, so nothing is recorded.
func changeRole[M any](ctx context.Context, o *Operations, w writes, actorID uuid.UUID, had, to models.ProjectRole, set func(context.Context) (*M, error)) (*M, error) {
	return o.DB.InTx(ctx, func(ctx context.Context) (*M, error) {
		updated, err := set(ctx)
		if err != nil || to == had {
			return updated, err
		}
		event := w.event(w.roleChanged, actorID)
		event.Before, event.After = audit_log.Fields{"role": had}, audit_log.Fields{"role": to}
		return updated, o.Audit.Record(ctx, event)
	})
}

// TellOfKeysLeft tells the owners of the projects where actorID made API keys
// for services and machines that these still work: in one project, in an
// organization's, or in every one when both are nil. It's for whoever goes
// without somebody removing them.
func TellOfKeysLeft(ctx context.Context, queries *db.DB, actorID uuid.UUID, projectID, orgID *uuid.UUID) error {
	_, err := queries.NotifyApiKeysLeft(ctx, db.NotifyApiKeysLeftParams{
		CreatedBy: actorID, ProjectID: projectID, OrganizationID: orgID,
		Kind: models.NotificationAPIKeysLeft, Category: string(models.NotificationCategoryAlert),
	})
	return err
}
