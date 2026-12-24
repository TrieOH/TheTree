package mercado_pago_provider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"payssage/errs"
	"payssage/models"
	"slices"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

func (p *Provider) Parse(ctx context.Context, _ *http.Request, rawBody []byte) (*models.ProviderNews, error) {
	var envelope struct {
		Type   string      `json:"type"`
		Action string      `json:"action"`
		UserID json.Number `json:"user_id"` // the MP account the payment belongs to
		Data   struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err := json.Unmarshal(rawBody, &envelope)
	if err != nil {
		return nil, fmt.Errorf("%w: decode envelope: %w", errs.ErrWebhookPayloadInvalid, err)
	}

	if envelope.Type == "mp-connect" && envelope.Action == "application.deauthorized" {
		return &models.ProviderNews{AccountGone: envelope.UserID.String()}, nil
	}
	if envelope.Type != "payment" {
		return nil, &errs.UnhandledWebhookEventError{EventType: envelope.Type}
	}
	if envelope.Data.ID == "" {
		return nil, errs.ErrWebhookMissingDataID
	}

	var mpResp *mpPaymentResponse
	intent, err := p.intents.GetByProviderTransactionID(ctx, "mercadopago", p.app.Sandbox, envelope.Data.ID)
	switch {
	case err == nil && !sameApp(intent.CollectorID, p.app.CollectorID):
		return nil, &errs.WebhookIntentNotFoundError{PaymentID: envelope.Data.ID}
	case err == nil:
		mpResp, err = p.fetchIntentPayment(ctx, intent, envelope.Data.ID)
	case errors.Is(err, database.ErrNotFound):
		intent, mpResp, err = p.resolveByReference(ctx, envelope.UserID.String(), envelope.Data.ID)
	default:
		err = fmt.Errorf("resolve intent for payment %s: %w", envelope.Data.ID, err)
	}
	if err != nil {
		return nil, err
	}

	err = p.apply(intent, mpResp)
	if err != nil {
		return nil, err
	}
	return &models.ProviderNews{Payment: intent}, nil
}

func sameApp(a, b *uuid.UUID) bool { return a == b || (a != nil && b != nil && *a == *b) }

// Refresh reads the intent's payment again. One whose answer was lost has no
// payment ID yet, and is found by its reference, the intent ID.
func (p *Provider) Refresh(ctx context.Context, intent *models.Intent) error {
	paymentID := intent.TransactionID()
	if paymentID == "" {
		found, err := p.searchPayment(ctx, intent)
		if err != nil {
			return err
		}
		return p.apply(intent, found)
	}
	resp, err := p.fetchIntentPayment(ctx, intent, paymentID)
	if err != nil {
		return err
	}
	return p.apply(intent, resp)
}

func (p *Provider) searchPayment(ctx context.Context, intent *models.Intent) (*mpPaymentResponse, error) {
	accessToken, err := p.intentToken(ctx, intent)
	if err != nil {
		return nil, err
	}
	var found struct {
		Results []mpPaymentResponse `json:"results"`
	}
	var mpErr map[string]any
	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+accessToken).
		SetQueryParam("external_reference", intent.ID.String()).
		SetResult(&found).
		SetResultError(&mpErr).
		Get(p.APIURL + "/v1/payments/search")
	if err != nil {
		return nil, fmt.Errorf("%w: mercadopago search payment request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.IsStatusFailure() {
		return nil, mapMPError(ctx, "search payment", resp.StatusCode(), resp.ResultError(), slog.String("intent_id", intent.ID.String()))
	}
	if len(found.Results) == 0 {
		return nil, errs.ErrNoPaymentAtProvider
	}
	return &found.Results[0], nil
}

func (p *Provider) fetchIntentPayment(ctx context.Context, intent *models.Intent, paymentID string) (*mpPaymentResponse, error) {
	accessToken, err := p.intentToken(ctx, intent)
	if err != nil {
		return nil, err
	}
	return p.fetchPayment(ctx, accessToken, paymentID, slog.String("intent_id", intent.ID.String()))
}

// intentToken is the access token of the intent's seller.
func (p *Provider) intentToken(ctx context.Context, intent *models.Intent) (string, error) {
	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.app.AppKey)
	if err != nil {
		return "", fmt.Errorf("resolve seller: %w", err)
	}
	accessToken, err := p.sellerAccessToken(ctx, seller)
	if err != nil {
		return "", err
	}
	if accessToken == "" {
		return "", &errs.WebhookSellerTokenMissingError{SellerID: seller.ID, IntentID: intent.ID}
	}
	return accessToken, nil
}

// resolveByReference finds the intent of a payment that no intent knows yet:
// checkout saves the intent before charging, so a payment whose answer was
// lost, or whose webhook beats checkout's update, has an intent without its
// payment ID. The payment's external_reference is the intent ID. The payment
// is read with a token of the MP account the webhook names, and the intent's
// seller must be that account, so a payment can't claim another tenant's
// intent.
func (p *Provider) resolveByReference(ctx context.Context, mpUserID, paymentID string) (*models.Intent, *mpPaymentResponse, error) {
	notFound := &errs.WebhookIntentNotFoundError{PaymentID: paymentID}
	if mpUserID == "" {
		return nil, nil, notFound
	}
	sellers, err := p.sellers.ListActiveByProviderUserID(ctx, "mercadopago", p.app.AppKey, mpUserID)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve sellers of MP user %s: %w", mpUserID, err)
	}

	// Any of the account's sellers can read the payment. A token error is
	// returned, not swallowed, so MercadoPago retries the webhook.
	var accessToken string
	var tokenErr error
	for i := range sellers {
		accessToken, err = p.sellerAccessToken(ctx, &sellers[i])
		if err != nil {
			tokenErr = err
			continue
		}
		if accessToken != "" {
			break
		}
	}
	if accessToken == "" {
		return nil, nil, cmp.Or(tokenErr, error(notFound))
	}

	mpResp, err := p.fetchPayment(ctx, accessToken, paymentID)
	if err != nil {
		return nil, nil, err
	}
	intentID, err := uuid.Parse(mpResp.ExternalReference)
	if err != nil {
		return nil, nil, notFound
	}
	intent, err := p.intents.GetByID(ctx, intentID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, nil, notFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("resolve intent %s: %w", intentID, err)
	}

	ownSeller := slices.ContainsFunc(sellers, func(s models.Seller) bool { return s.ID == intent.SellerID })
	var providerData models.MercadoPagoIntentData
	_ = json.Unmarshal(intent.ProviderData, &providerData)
	// A payment ID already on the intent is another payment for it: leave it.
	otherPayment := providerData.TransactionID != "" && providerData.TransactionID != paymentID
	if intent.Provider != "mercadopago" || !ownSeller || otherPayment {
		return nil, nil, notFound
	}
	return intent, mpResp, nil
}

func (p *Provider) fetchPayment(ctx context.Context, accessToken, paymentID string, attrs ...any) (*mpPaymentResponse, error) {
	var mpResp mpPaymentResponse
	var mpErr map[string]any
	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+accessToken).
		SetResult(&mpResp).
		SetResultError(&mpErr).
		Get(p.APIURL + "/v1/payments/" + paymentID)
	if err != nil {
		return nil, fmt.Errorf("%w: mercadopago fetch payment request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.IsStatusFailure() {
		return nil, mapMPError(ctx, "fetch payment", resp.StatusCode(), resp.ResultError(),
			append(attrs, slog.String("payment_id", paymentID))...)
	}
	return &mpResp, nil
}
