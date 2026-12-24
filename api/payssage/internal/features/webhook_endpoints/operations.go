package webhook_endpoints

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/events"
	"payssage/internal/netguard"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Deps struct {
	DB      *sqlc.DB
	Authz   *authz.Service
	Trusted netguard.Trusted
	Events  *events.Emitter
	Tx      database.TxRunner
	Audit   *audit.Log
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
	return o.save(ctx, models.AuditEndpointCreated, endpoint)
}

func newSecret() string {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret) // never fails
	return hex.EncodeToString(secret)
}

// save writes an endpoint and records it. The address isn't recorded: some
// apps put a secret in theirs.
func (o *Operations) save(ctx context.Context, action models.AuditAction, endpoint models.WebhookEndpoint) (*models.WebhookEndpoint, error) {
	event := audit.Event{Action: action, WalletID: &endpoint.WalletID, After: audit.Fields{
		"name": endpoint.Name, "paused": endpoint.Paused, "event_types": endpoint.EventTypes,
	}}
	var saved *models.WebhookEndpoint
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		written, err := o.write(ctx, endpoint)
		if err != nil {
			return err
		}
		saved, event.Target = written, &written.ID
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return saved, err
}

// write makes the endpoint when it has no ID, and changes it otherwise.
func (o *Operations) write(ctx context.Context, e models.WebhookEndpoint) (*models.WebhookEndpoint, error) {
	types := append([]string{}, e.EventTypes...) // never null
	if e.ID == uuid.Nil() {
		return o.DB.CreateWebhookEndpoint(ctx, sqlc.CreateWebhookEndpointParams{
			WalletID: e.WalletID, Name: e.Name, Url: e.URL, Secret: e.Secret, EventTypes: types,
		})
	}
	return o.DB.UpdateWebhookEndpoint(ctx, sqlc.UpdateWebhookEndpointParams{
		ID: e.ID, Name: e.Name, Url: e.URL, Secret: e.Secret, Paused: e.Paused, EventTypes: types,
	})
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
	updated, err := o.save(ctx, models.AuditEndpointChanged, *endpoint)
	if err != nil {
		return nil, err
	}
	if resumed {
		waiting, err := o.DB.ListWaitingWebhookDeliveries(ctx, updated.ID)
		if err != nil {
			return nil, err
		}
		o.Events.Send(ctx, events.Waiting(waiting))
	}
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
	return o.save(ctx, models.AuditEndpointNewSecret, *endpoint)
}

// TestWebhookEndpoint sends a test event to this endpoint only, paused or
// not.
func (o *Operations) TestWebhookEndpoint(ctx context.Context, endpointID uuid.UUID) (*models.WebhookDelivery, error) {
	endpoint, err := o.GetWebhookEndpoint(ctx, endpointID)
	if err != nil {
		return nil, err
	}
	o.Audit.Observe(ctx, audit.Event{Action: models.AuditEndpointTested, WalletID: &endpoint.WalletID, Target: &endpoint.ID})
	return o.Events.Test(ctx, endpoint)
}

func (o *Operations) DeleteWebhookEndpoint(ctx context.Context, endpointID uuid.UUID) error {
	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, endpointID)
	if err != nil {
		return err
	}
	_, err = o.Authz.Wallet(ctx, endpoint.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	event := audit.Event{Action: models.AuditEndpointDeleted, WalletID: &endpoint.WalletID, Target: &endpoint.ID, Before: audit.Fields{"name": endpoint.Name}}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.DeleteWebhookEndpoint(ctx, endpointID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}

func (o *Operations) GetWebhookEndpoint(ctx context.Context, endpointID uuid.UUID) (*models.WebhookEndpoint, error) {
	endpoint, err := o.DB.GetWebhookEndpointByID(ctx, endpointID)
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

	return o.DB.ListWebhookEndpointsByWallet(ctx, walletID)
}
