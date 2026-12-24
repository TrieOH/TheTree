package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"payssage/errs"
	"payssage/models"
)

func refSeller(id uuid.UUID) models.Seller {
	expires := new(time.Now().Add(time.Hour))
	//nolint:gosec // test fixture, not a real credential
	creds, _ := json.Marshal(models.MercadoPagoCredentials{AccessToken: "TEST_SELLER_AT", ExpiresAt: expires})
	return models.Seller{ID: id, WalletID: uuid.NewV7(), Provider: "mercadopago", ProviderUserID: "555", Credentials: creds}
}

// newRefProvider is a Provider with intent saved without its payment's ID,
// like one whose charge never answered, and whose MercadoPago answers with the
// intent's payment.
func newRefProvider(t *testing.T, intent *models.Intent, seller models.Seller) *Provider {
	t.Helper()
	db := newDB(t, &seller)
	if intent.SellerID != seller.ID {
		other := refSeller(intent.SellerID)
		other.ProviderUserID = "556"
		db.addSeller(&other)
	}
	data := intent.ProviderData
	if data == nil {
		data = json.RawMessage(`{}`)
	}
	db.exec(`INSERT INTO intents (id, wallet_id, seller_id, amount_cents, currency, provider, status, provider_data)
		SELECT $1, wallet_id, id, 1000, 'BRL', $3, 'pending', $4 FROM sellers WHERE id = $2`, intent.ID, intent.SellerID, intent.Provider, data)

	mp := newMP(t, ok(`{"id": 987, "status": "approved", "status_detail": "accredited", "external_reference": "`+intent.ID.String()+`"}`))
	return newProvider(t, mp, db)
}

const refWebhook = `{"type": "payment", "action": "payment.updated", "user_id": 555, "data": {"id": "987"}}`

func TestParse_FindsIntentByExternalReference(t *testing.T) {
	seller := refSeller(uuid.NewV7())
	intent := &models.Intent{ID: uuid.NewV7(), SellerID: seller.ID, Provider: "mercadopago", Status: models.IntentStatusPending}
	p := newRefProvider(t, intent, seller)

	res, err := p.Parse(context.Background(), nil, []byte(refWebhook))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if res.Payment.ID != intent.ID || res.Payment.Status != models.IntentStatusSucceeded {
		t.Fatalf("got intent %s, %s", res.Payment.ID, res.Payment.Status)
	}
	var data models.MercadoPagoIntentData
	_ = json.Unmarshal(res.Payment.ProviderData, &data)
	if data.TransactionID != "987" {
		t.Fatalf("payment ID not set on the intent: %+v", data)
	}
}

func TestParse_ReferenceFallbackRejects(t *testing.T) {
	seller := refSeller(uuid.NewV7())
	cases := map[string]struct {
		intent  *models.Intent
		webhook string
	}{
		"intent of another seller": {
			intent:  &models.Intent{ID: uuid.NewV7(), SellerID: uuid.NewV7(), Provider: "mercadopago"},
			webhook: refWebhook,
		},
		"intent already has another payment": {
			intent: &models.Intent{
				ID: uuid.NewV7(), SellerID: seller.ID, Provider: "mercadopago",
				ProviderData: json.RawMessage(`{"transaction_id": "111"}`),
			},
			webhook: refWebhook,
		},
		"no user_id": {
			intent:  &models.Intent{ID: uuid.NewV7(), SellerID: seller.ID, Provider: "mercadopago"},
			webhook: `{"type": "payment", "data": {"id": "987"}}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := newRefProvider(t, tc.intent, seller)
			_, err := p.Parse(context.Background(), nil, []byte(tc.webhook))
			if _, ok := errors.AsType[*errs.WebhookIntentNotFoundError](err); !ok {
				t.Fatalf("want WebhookIntentNotFoundError, got %v", err)
			}
		})
	}
}
