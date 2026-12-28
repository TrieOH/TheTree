package app_keys

import (
	"context"
	"uuid"

	"Informd/models"
)

func (o *Operations) ListOrganizationKeys(ctx context.Context, organizationID uuid.UUID) ([]models.AppKey, error) {
	return o.list(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) CreateOrganizationKey(ctx context.Context, organizationID uuid.UUID, body models.CreateAppKeyInput) (*models.CreatedAppKey, error) {
	return o.create(ctx, models.AtOrganization(organizationID), body)
}

func (o *Operations) ListNamespaceKeys(ctx context.Context, namespaceID uuid.UUID) ([]models.AppKey, error) {
	return o.list(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) CreateNamespaceKey(ctx context.Context, namespaceID uuid.UUID, body models.CreateAppKeyInput) (*models.CreatedAppKey, error) {
	return o.create(ctx, models.AtNamespace(namespaceID), body)
}

func (o *Operations) ListGroupKeys(ctx context.Context, groupID uuid.UUID) ([]models.AppKey, error) {
	return o.list(ctx, models.AtGroup(groupID))
}

func (o *Operations) CreateGroupKey(ctx context.Context, groupID uuid.UUID, body models.CreateAppKeyInput) (*models.CreatedAppKey, error) {
	return o.create(ctx, models.AtGroup(groupID), body)
}
