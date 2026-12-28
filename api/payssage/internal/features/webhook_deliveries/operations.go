package webhook_deliveries

import (
	"context"
	"uuid"

	"payssage/gen/db"
	"payssage/gen/jobs"
	"payssage/internal/features/audit_log"
	"payssage/internal/features/webhook_events"
	"payssage/internal/rules/authz"
	"payssage/models"

	"resty.dev/v3"
)

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	Events *webhook_events.Emitter
	Audit  *audit_log.Log
	// HTTPClient sends the webhooks, only to addresses we may call.
	HTTPClient *resty.Client
	Queue      *jobs.Queue
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) GetWebhookDelivery(ctx context.Context, deliveryID uuid.UUID) (*models.WebhookDelivery, error) {
	delivery, err := o.DB.GetWebhookDeliveryByID(ctx, deliveryID)
	if err != nil {
		return nil, err
	}

	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, delivery.EndpointID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, endpoint.WalletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return delivery, nil
}

func (o *Operations) ListWebhookDeliveries(ctx context.Context, endpointID uuid.UUID, status *string, cursor *uuid.UUID, limit *int) (*models.DeliveryPage, error) {
	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, endpointID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, endpoint.WalletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return models.NewPage(limit, func(d *models.WebhookDelivery) uuid.UUID { return d.ID }, func(limit int) ([]models.WebhookDelivery, error) {
		return o.DB.ListWebhookDeliveriesByEndpoint(ctx, db.ListWebhookDeliveriesByEndpointParams{
			EndpointID: endpointID, Status: status, Cursor: cursor, MaxRows: limit,
		})
	})
}

// ResendWebhookDelivery sends an event to its endpoint again, delivered before
// or not. It carries the same event_id, so the app can tell.
func (o *Operations) ResendWebhookDelivery(ctx context.Context, deliveryID uuid.UUID) (*models.WebhookDelivery, error) {
	delivery, err := o.DB.GetWebhookDeliveryByID(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, delivery.EndpointID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, endpoint.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	reset, err := o.DB.ResetWebhookDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	o.Events.Send(ctx, webhook_events.Waiting([]models.WebhookDelivery{*reset}))
	o.Audit.Observe(ctx, audit_log.Event{Action: models.AuditDeliveryResent, WalletID: &endpoint.WalletID, Target: &deliveryID})
	return reset, nil
}
