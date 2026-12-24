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
	"payssage/ports"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

func refSeller(id uuid.UUID) models.Seller {
	expires := new(time.Now().Add(time.Hour))
	//nolint:gosec // test fixture, not a real credential
	creds, _ := json.Marshal(models.MercadoPagoCredentials{AccessToken: "TEST_SELLER_AT", ExpiresAt: expires})
	return models.Seller{ID: id, Provider: "mercadopago", ProviderUserID: "555", Credentials: creds}
}

// newRefProvider is a Provider whose intents know intent by ID and none by
// payment ID, like an intent saved before its charge answered, and whose
// MercadoPago answers with the intent's payment. It returns the captor of
// the intents it saves.
func newRefProvider(t *testing.T, intent *models.Intent, sellers ...models.Seller) (*Provider, matchers.ArgumentCaptor[models.Intent]) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	notFound := &database.NotFoundError{Named: errs.ErrIntentNotFound}

	intents := mock.Mock[ports.IntentRepo](ctrl)
	_ = mock.When(intents.GetByProviderTransactionID(mock.AnyContext(), mock.Any[string](), mock.Any[bool](), mock.Any[string]())).ThenReturn(nil, notFound)
	stored := new(*intent)
	_ = mock.When(intents.GetByID(mock.AnyContext(), mock.Equal(intent.ID))).ThenReturn(stored, nil)
	_ = mock.When(intents.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenReturn(nil, notFound)
	saved := mock.Captor[models.Intent]()
	_ = mock.When(intents.Update(mock.AnyContext(), saved.Capture())).ThenAnswer(func(args []any) []any {
		in := new(args[1].(models.Intent))
		return []any{in, nil}
	})

	sellerRepo := mock.Mock[ports.SellerRepo](ctrl)
	_ = mock.When(sellerRepo.ListActiveByProviderUserID(mock.AnyContext(), mock.Any[string](), mock.Any[bool](), mock.Equal("555"))).ThenReturn(sellers, nil)

	mp := newMP(t, ok(`{"id": 987, "status": "approved", "status_detail": "accredited", "external_reference": "`+intent.ID.String()+`"}`))
	return newProvider(t, mp, deps{intents: intents, sellers: sellerRepo}), saved
}

const refWebhook = `{"type": "payment", "action": "payment.updated", "user_id": 555, "data": {"id": "987"}}`

func TestParse_FindsIntentByExternalReference(t *testing.T) {
	seller := refSeller(uuid.NewV7())
	intent := &models.Intent{ID: uuid.NewV7(), SellerID: seller.ID, Provider: "mercadopago", Status: models.IntentStatusPending}
	p, saved := newRefProvider(t, intent, seller)

	res, err := p.Parse(context.Background(), nil, []byte(refWebhook))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if res.ID != intent.ID || res.Status != models.IntentStatusSucceeded {
		t.Fatalf("got intent %s, %s", res.ID, res.Status)
	}
	if len(saved.Values()) != 1 {
		t.Fatalf("want the intent saved once, got %d saves", len(saved.Values()))
	}
	var data models.MercadoPagoIntentData
	_ = json.Unmarshal(saved.Last().ProviderData, &data)
	if data.TransactionID != "987" {
		t.Fatalf("payment ID not saved on the intent: %+v", data)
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
			p, saved := newRefProvider(t, tc.intent, seller)
			_, err := p.Parse(context.Background(), nil, []byte(tc.webhook))
			if _, ok := errors.AsType[*errs.WebhookIntentNotFoundError](err); !ok {
				t.Fatalf("want WebhookIntentNotFoundError, got %v", err)
			}
			if len(saved.Values()) != 0 {
				t.Fatal("intent was updated")
			}
		})
	}
}
