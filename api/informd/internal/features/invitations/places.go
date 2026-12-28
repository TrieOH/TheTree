package invitations

import (
	"context"
	"uuid"

	"Informd/models"
)

func (o *Operations) ListOrganizationInvitations(ctx context.Context, organizationID uuid.UUID) ([]models.Invitation, error) {
	return o.list(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) InviteToOrganization(ctx context.Context, organizationID uuid.UUID, body models.InviteInput) (*models.Invitation, error) {
	return o.invite(ctx, models.AtOrganization(organizationID), body)
}

func (o *Operations) ListNamespaceInvitations(ctx context.Context, namespaceID uuid.UUID) ([]models.Invitation, error) {
	return o.list(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) InviteToNamespace(ctx context.Context, namespaceID uuid.UUID, body models.InviteInput) (*models.Invitation, error) {
	return o.invite(ctx, models.AtNamespace(namespaceID), body)
}

func (o *Operations) ListGroupInvitations(ctx context.Context, groupID uuid.UUID) ([]models.Invitation, error) {
	return o.list(ctx, models.AtGroup(groupID))
}

func (o *Operations) InviteToGroup(ctx context.Context, groupID uuid.UUID, body models.InviteInput) (*models.Invitation, error) {
	return o.invite(ctx, models.AtGroup(groupID), body)
}

func (o *Operations) ListFormInvitations(ctx context.Context, formID uuid.UUID) ([]models.Invitation, error) {
	return o.list(ctx, models.AtForm(formID))
}

func (o *Operations) InviteToForm(ctx context.Context, formID uuid.UUID, body models.InviteInput) (*models.Invitation, error) {
	return o.invite(ctx, models.AtForm(formID), body)
}
