package deletion

import (
	"context"
	"uuid"

	"Informd/models"
)

func (o *Operations) PreviewOrganizationDeletion(ctx context.Context, organizationID uuid.UUID) (*models.Deletion, error) {
	return o.preview(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) DeleteOrganization(ctx context.Context, organizationID uuid.UUID) error {
	return o.delete(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) RestoreOrganization(ctx context.Context, organizationID uuid.UUID) error {
	return o.restore(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) PreviewNamespaceDeletion(ctx context.Context, namespaceID uuid.UUID) (*models.Deletion, error) {
	return o.preview(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) DeleteNamespace(ctx context.Context, namespaceID uuid.UUID) error {
	return o.delete(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) RestoreNamespace(ctx context.Context, namespaceID uuid.UUID) error {
	return o.restore(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) PreviewGroupDeletion(ctx context.Context, groupID uuid.UUID) (*models.Deletion, error) {
	return o.preview(ctx, models.AtGroup(groupID))
}

func (o *Operations) DeleteGroup(ctx context.Context, groupID uuid.UUID) error {
	return o.delete(ctx, models.AtGroup(groupID))
}

func (o *Operations) RestoreGroup(ctx context.Context, groupID uuid.UUID) error {
	return o.restore(ctx, models.AtGroup(groupID))
}

func (o *Operations) PreviewFormDeletion(ctx context.Context, formID uuid.UUID) (*models.Deletion, error) {
	return o.preview(ctx, models.AtForm(formID))
}

func (o *Operations) DeleteForm(ctx context.Context, formID uuid.UUID) error {
	return o.delete(ctx, models.AtForm(formID))
}

func (o *Operations) RestoreForm(ctx context.Context, formID uuid.UUID) error {
	return o.restore(ctx, models.AtForm(formID))
}
