package webhook_endpoints

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/events"
	"payssage/internal/netguard"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Endpoints  ports.WebhookEndpointRepo
	Wallets    ports.WalletRepo
	Orgs       ports.OrganizationRepo
	Authz      *authz.Service
	Trusted    netguard.Trusted
	Deliveries ports.WebhookDeliveryRepo
	Events     *events.Emitter
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Every operation asks for an admin, reads included: an endpoint receives
// all of the wallet's payment events, and reading one returns the secret
// that signs them.

func (o *Operations) CreateWebhookEndpoint(ctx context.Context, input models.CreateWebhookEndpointInput) (*models.WebhookEndpoint, error) {
	_, err := o.Authz.Wallet(ctx, input.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	err = o.Trusted.CheckURL(input.URL)
	if err != nil {
		return nil, errs.ErrWebhookURLNotAllowed
	}

	endpoint := models.WebhookEndpoint{WalletID: input.WalletID, Name: input.Name, URL: input.URL, Secret: newSecret()}
	if input.EventTypes != nil {
		endpoint.EventTypes = *input.EventTypes
	}
	created, err := o.Endpoints.Create(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	o.log(ctx, "webhook_endpoint.create", created)
	return created, nil
}

func newSecret() string {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret) // never fails
	return hex.EncodeToString(secret)
}

func (*Operations) log(ctx context.Context, action string, endpoint *models.WebhookEndpoint) {
	audit.Log(ctx, action, slog.String("wallet_id", endpoint.WalletID.String()), slog.String("endpoint_id", endpoint.ID.String()))
}

// UpdateWebhookEndpoint changes what the request carries. While an endpoint is
// paused its events wait, and they are sent once it's back on.
func (o *Operations) UpdateWebhookEndpoint(ctx context.Context, input models.UpdateWebhookEndpointInput) (*models.WebhookEndpoint, error) {
	endpoint, err := o.GetWebhookEndpoint(ctx, input.EndpointID)
	if err != nil {
		return nil, err
	}
	if input.URL != nil {
		err = o.Trusted.CheckURL(*input.URL)
		if err != nil {
			return nil, errs.ErrWebhookURLNotAllowed
		}
		endpoint.URL = *input.URL
	}
	if input.Name != nil {
		endpoint.Name = *input.Name
	}
	if input.EventTypes != nil {
		endpoint.EventTypes = *input.EventTypes
	}
	resumed := input.Paused != nil && !*input.Paused && endpoint.Paused
	if input.Paused != nil {
		endpoint.Paused = *input.Paused
	}
	updated, err := o.Endpoints.Update(ctx, *endpoint)
	if err != nil {
		return nil, err
	}
	if resumed {
		waiting, err := o.Deliveries.ListWaiting(ctx, updated.ID)
		if err != nil {
			return nil, err
		}
		o.Events.Send(ctx, events.Waiting(waiting))
	}
	o.log(ctx, "webhook_endpoint.update", updated)
	return updated, nil
}

// RotateWebhookSecret gives the endpoint a new secret. What fails until the
// app has it is sent again later, signed with the new one.
func (o *Operations) RotateWebhookSecret(ctx context.Context, endpointID uuid.UUID) (*models.WebhookEndpoint, error) {
	endpoint, err := o.GetWebhookEndpoint(ctx, endpointID)
	if err != nil {
		return nil, err
	}
	endpoint.Secret = newSecret()
	updated, err := o.Endpoints.Update(ctx, *endpoint)
	if err != nil {
		return nil, err
	}
	o.log(ctx, "webhook_endpoint.new_secret", updated)
	return updated, nil
}

// TestWebhookEndpoint sends a test event to this endpoint only, paused or
// not.
func (o *Operations) TestWebhookEndpoint(ctx context.Context, endpointID uuid.UUID) (*models.WebhookDelivery, error) {
	endpoint, err := o.GetWebhookEndpoint(ctx, endpointID)
	if err != nil {
		return nil, err
	}
	return o.Events.Test(ctx, endpoint)
}

func (o *Operations) DeleteWebhookEndpoint(ctx context.Context, endpointID uuid.UUID) error {
	endpoint, err := o.Endpoints.GetByID(ctx, endpointID)
	if err != nil {
		return err
	}
	_, err = o.Authz.Wallet(ctx, endpoint.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	err = o.Endpoints.Delete(ctx, endpointID)
	if err != nil {
		return err
	}
	o.log(ctx, "webhook_endpoint.delete", endpoint)
	return nil
}

func (o *Operations) GetWebhookEndpoint(ctx context.Context, endpointID uuid.UUID) (*models.WebhookEndpoint, error) {
	endpoint, err := o.Endpoints.GetByID(ctx, endpointID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Wallet(ctx, endpoint.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	return endpoint, nil
}

func (o *Operations) ListWebhookEndpoints(ctx context.Context, walletID uuid.UUID) ([]models.WebhookEndpoint, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}

	return o.Endpoints.ListByWallet(ctx, walletID)
}
