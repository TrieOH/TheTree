package webhooks

import (
	"context"
	"uuid"

	"Informd/models"
)

func (o *Operations) ListOrganizationWebhooks(ctx context.Context, organizationID uuid.UUID) ([]models.Webhook, error) {
	return o.list(ctx, models.AtOrganization(organizationID))
}

func (o *Operations) CreateOrganizationWebhook(ctx context.Context, organizationID uuid.UUID, body models.CreateWebhookInput) (*models.Webhook, error) {
	return o.create(ctx, models.AtOrganization(organizationID), body)
}

func (o *Operations) ListNamespaceWebhooks(ctx context.Context, namespaceID uuid.UUID) ([]models.Webhook, error) {
	return o.list(ctx, models.AtNamespace(namespaceID))
}

func (o *Operations) CreateNamespaceWebhook(ctx context.Context, namespaceID uuid.UUID, body models.CreateWebhookInput) (*models.Webhook, error) {
	return o.create(ctx, models.AtNamespace(namespaceID), body)
}

func (o *Operations) ListGroupWebhooks(ctx context.Context, groupID uuid.UUID) ([]models.Webhook, error) {
	return o.list(ctx, models.AtGroup(groupID))
}

func (o *Operations) CreateGroupWebhook(ctx context.Context, groupID uuid.UUID, body models.CreateWebhookInput) (*models.Webhook, error) {
	return o.create(ctx, models.AtGroup(groupID), body)
}
