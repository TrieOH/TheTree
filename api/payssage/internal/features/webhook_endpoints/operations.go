// Package webhook_endpoints is the webhook endpoints feature: its repo,
// handlers and operations. Build wires it.
package webhook_endpoints

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/internal/netguard"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Endpoints ports.WebhookEndpointRepo
	Wallets   ports.WalletRepo
	Orgs      ports.OrganizationRepo
	Authz     *authz.Service
	// Trusted is the operator's allowlist of internal webhook hosts.
	Trusted netguard.Trusted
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

	secretBytes := make([]byte, 32)
	_, err = rand.Read(secretBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to generate secret: %w", err)
	}
	secret := hex.EncodeToString(secretBytes)

	endpoint := models.WebhookEndpoint{
		WalletID: input.WalletID,
		Name:     input.Name,
		URL:      input.URL,
		Secret:   secret,
	}

	return o.Endpoints.Create(ctx, endpoint)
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

	return o.Endpoints.Delete(ctx, endpointID)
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
