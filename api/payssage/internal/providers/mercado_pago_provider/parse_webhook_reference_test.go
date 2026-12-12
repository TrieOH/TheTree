package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"payssage/errs"
	"payssage/internal/config"
	"payssage/models"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/database"

	"resty.dev/v3"
)

// refIntents knows one intent by ID and none by payment ID, like an intent
// saved before its charge answered.
type refIntents struct {
	ports.IntentRepo

	intent  *models.Intent
	updated *models.Intent
}

func (f *refIntents) GetByProviderTransactionID(context.Context, string, string) (*models.Intent, error) {
	return nil, &database.NotFoundError{Named: errs.ErrIntentNotFound}
}

func (f *refIntents) GetByID(_ context.Context, id uuid.UUID) (*models.Intent, error) {
	if f.intent == nil || f.intent.ID != id {
		return nil, &database.NotFoundError{Named: errs.ErrIntentNotFound}
	}
	c := *f.intent
	return &c, nil
}

func (f *refIntents) Update(_ context.Context, in models.Intent) (*models.Intent, error) {
	f.updated = &in
	return &in, nil
}

// paymentStub answers every request with one MercadoPago payment.
type paymentStub struct{ body string }

func (s paymentStub) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(s.body)),
		Request:    r,
	}, nil
}

type refSellers struct {
	ports.SellerRepo

	byUser map[string][]models.Seller
}

func (f *refSellers) ListActiveByProviderUserID(_ context.Context, _, userID string) ([]models.Seller, error) {
	return f.byUser[userID], nil
}

func refSeller(id uuid.UUID) models.Seller {
	expires := time.Now().Add(time.Hour)
	//nolint:gosec // test fixture, not a real credential
	creds, _ := json.Marshal(models.MercadoPagoCredentials{AccessToken: "TEST_SELLER_AT", ExpiresAt: &expires})
	return models.Seller{ID: id, Provider: "mercadopago", ProviderUserID: "555", Credentials: creds}
}

func newRefProvider(intent *models.Intent, sellers ...models.Seller) (*Provider, *refIntents) {
	intents := &refIntents{intent: intent}
	body := `{"id": 987, "status": "approved", "status_detail": "accredited", "external_reference": "` + intent.ID.String() + `"}`
	return &Provider{
		cfg:        config.MercadoPagoConfig{MpAccessToken: "TEST_ACCESS_TOKEN"},
		intents:    intents,
		sellers:    &refSellers{byUser: map[string][]models.Seller{"555": sellers}},
		httpClient: resty.New().SetTransport(paymentStub{body: body}),
	}, intents
}

const refWebhook = `{"type": "payment", "action": "payment.updated", "user_id": 555, "data": {"id": "987"}}`

func TestParse_FindsIntentByExternalReference(t *testing.T) {
	seller := refSeller(uuid.NewV7())
	intent := &models.Intent{ID: uuid.NewV7(), SellerID: seller.ID, Provider: "mercadopago", Status: models.IntentStatusPending}
	p, intents := newRefProvider(intent, seller)

	res, err := p.Parse(context.Background(), nil, []byte(refWebhook))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if res.IntentID != intent.ID || res.EventType != "payment.succeeded" {
		t.Fatalf("got intent %s event %s", res.IntentID, res.EventType)
	}
	var data models.MercadoPagoIntentData
	_ = json.Unmarshal(intents.updated.ProviderData, &data)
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
			p, intents := newRefProvider(tc.intent, seller)
			_, err := p.Parse(context.Background(), nil, []byte(tc.webhook))
			if _, ok := errors.AsType[*errs.WebhookIntentNotFoundError](err); !ok {
				t.Fatalf("want WebhookIntentNotFoundError, got %v", err)
			}
			if intents.updated != nil {
				t.Fatal("intent was updated")
			}
		})
	}
}
