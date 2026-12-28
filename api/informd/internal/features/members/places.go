package members

import (
	"context"
	"uuid"

	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

func (o *Operations) ListOrganizationMembers(ctx context.Context, organizationID uuid.UUID) ([]models.Member, error) {
	return o.list(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) SetOrganizationMemberRole(ctx context.Context, organizationID, userID uuid.UUID, body models.SetRoleInput) (*models.Member, error) {
	return o.setRole(ctx, models.AtOrganization(organizationID), userID, body.Role)
}

func (o *Operations) RemoveOrganizationMember(ctx context.Context, caller *idx.Identity, organizationID, userID uuid.UUID) error {
	return o.remove(ctx, caller, models.AtOrganization(organizationID), userID)
}

func (o *Operations) ListNamespaceMembers(ctx context.Context, namespaceID uuid.UUID) ([]models.Member, error) {
	return o.list(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) SetNamespaceMemberRole(ctx context.Context, namespaceID, userID uuid.UUID, body models.SetRoleInput) (*models.Member, error) {
	return o.setRole(ctx, models.AtNamespace(namespaceID), userID, body.Role)
}

func (o *Operations) RemoveNamespaceMember(ctx context.Context, caller *idx.Identity, namespaceID, userID uuid.UUID) error {
	return o.remove(ctx, caller, models.AtNamespace(namespaceID), userID)
}

func (o *Operations) ListGroupMembers(ctx context.Context, groupID uuid.UUID) ([]models.Member, error) {
	return o.list(ctx, models.AtGroup(groupID))
}

func (o *Operations) SetGroupMemberRole(ctx context.Context, groupID, userID uuid.UUID, body models.SetRoleInput) (*models.Member, error) {
	return o.setRole(ctx, models.AtGroup(groupID), userID, body.Role)
}

func (o *Operations) RemoveGroupMember(ctx context.Context, caller *idx.Identity, groupID, userID uuid.UUID) error {
	return o.remove(ctx, caller, models.AtGroup(groupID), userID)
}

func (o *Operations) ListFormMembers(ctx context.Context, formID uuid.UUID) ([]models.Member, error) {
	return o.list(ctx, models.AtForm(formID))
}

func (o *Operations) SetFormMemberRole(ctx context.Context, formID, userID uuid.UUID, body models.SetRoleInput) (*models.Member, error) {
	return o.setRole(ctx, models.AtForm(formID), userID, body.Role)
}

func (o *Operations) RemoveFormMember(ctx context.Context, caller *idx.Identity, formID, userID uuid.UUID) error {
	return o.remove(ctx, caller, models.AtForm(formID), userID)
}
