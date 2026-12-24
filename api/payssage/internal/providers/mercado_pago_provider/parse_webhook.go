package mercado_pago_provider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"slices"
	"strings"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

// disputeTopic is the webhook a dispute has of its own. The payment's may come
// too. Not recorded: its shape is from MercadoPago's docs.
const disputeTopic = "topic_chargebacks_wh"

// anyID is an ID that comes as text in some webhooks, and as a number in
// others.
type anyID string

func (id *anyID) UnmarshalJSON(raw []byte) error {
	*id = anyID(strings.Trim(string(raw), `"`))
	if *id == "null" {
		*id = ""
	}
	return nil
}

func (p *Provider) Parse(ctx context.Context, _ *http.Request, rawBody []byte) (*models.ProviderNews, error) {
	var envelope struct {
		Type   string      `json:"type"`
		Action string      `json:"action"`
		UserID json.Number `json:"user_id"` // the MP account the payment belongs to
		Data   struct {
			ID        anyID `json:"id"`
			PaymentID anyID `json:"payment_id"`
		} `json:"data"`
	}
	err := json.Unmarshal(rawBody, &envelope)
	if err != nil {
		return nil, fmt.Errorf("%w: decode envelope: %w", errs.ErrWebhookPayloadInvalid, err)
	}

	if envelope.Type == "mp-connect" && envelope.Action == "application.deauthorized" {
		return &models.ProviderNews{AccountGone: envelope.UserID.String()}, nil
	}
	if envelope.Type != "payment" && envelope.Type != disputeTopic {
		return nil, &errs.UnhandledWebhookEventError{EventType: envelope.Type}
	}
	if envelope.Data.ID == "" {
		return nil, errs.ErrWebhookMissingDataID
	}
	paymentID := string(envelope.Data.ID)
	if envelope.Type == disputeTopic {
		// Only a sign to read the payment again: the dispute is on it.
		paymentID = string(envelope.Data.PaymentID)
		if paymentID == "" {
			paymentID, err = p.disputedPayment(ctx, envelope.UserID.String(), string(envelope.Data.ID))
			if err != nil {
				return nil, err
			}
		}
	}

	var mpResp *mpPaymentResponse
	intent, err := p.db.GetIntentByProviderTransactionID(ctx, sqlc.GetIntentByProviderTransactionIDParams{
		Provider: "mercadopago", Sandbox: p.app.Sandbox, TransactionID: paymentID,
	})
	switch {
	case err == nil && !sameApp(intent.CollectorID, p.app.CollectorID):
		return nil, &errs.WebhookIntentNotFoundError{PaymentID: paymentID}
	case err == nil:
		mpResp, err = p.fetchIntentPayment(ctx, intent, paymentID)
	case errors.Is(err, database.ErrNotFound):
		intent, mpResp, err = p.resolveByReference(ctx, envelope.UserID.String(), paymentID)
	default:
		err = fmt.Errorf("resolve intent for payment %s: %w", paymentID, err)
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
	seller, err := p.seller(ctx, intent.SellerID)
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
	sellers, accessToken, err := p.accountToken(ctx, mpUserID)
	if err != nil {
		return nil, nil, err
	}
	if accessToken == "" {
		return nil, nil, notFound
	}

	mpResp, err := p.fetchPayment(ctx, accessToken, paymentID)
	if err != nil {
		return nil, nil, err
	}
	intentID, err := uuid.Parse(mpResp.ExternalReference)
	if err != nil {
		return nil, nil, notFound
	}
	intent, err := p.db.GetIntentByID(ctx, intentID)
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

// accountToken finds the sellers of an MP account, and a token that reads its
// payments: any of them can. It is empty when the account isn't a seller.
func (p *Provider) accountToken(ctx context.Context, mpUserID string) ([]models.Seller, string, error) {
	if mpUserID == "" {
		return nil, "", nil
	}
	sellers, err := p.db.ListActiveSellersByProviderUserID(ctx, sqlc.ListActiveSellersByProviderUserIDParams{
		Provider: "mercadopago", Sandbox: p.app.Sandbox, CollectorID: p.app.CollectorID, ProviderUserID: mpUserID,
	})
	if err != nil {
		return nil, "", fmt.Errorf("resolve sellers of MP user %s: %w", mpUserID, err)
	}
	// A token error is returned, not swallowed, so MercadoPago retries the
	// webhook.
	var tokenErr error
	for i := range sellers {
		accessToken, err := p.sellerAccessToken(ctx, &sellers[i])
		if err == nil && accessToken != "" {
			return sellers, accessToken, nil
		}
		tokenErr = cmp.Or(tokenErr, err)
	}
	return sellers, "", tokenErr
}

// disputedPayment asks which payment a dispute is about.
func (p *Provider) disputedPayment(ctx context.Context, mpUserID, disputeID string) (string, error) {
	_, accessToken, err := p.accountToken(ctx, mpUserID)
	if err != nil {
		return "", err
	}
	if accessToken == "" {
		return "", &errs.WebhookIntentNotFoundError{PaymentID: "of dispute " + disputeID}
	}
	var dispute struct {
		Payments []anyID `json:"payments"`
	}
	var mpErr map[string]any
	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+accessToken).
		SetResult(&dispute).
		SetResultError(&mpErr).
		Get(p.APIURL + "/v1/chargebacks/" + url.PathEscape(disputeID))
	if err != nil {
		return "", fmt.Errorf("%w: mercadopago fetch dispute request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.IsStatusFailure() {
		return "", mapMPError(ctx, "fetch dispute", resp.StatusCode(), resp.ResultError(), slog.String("dispute_id", disputeID))
	}
	if len(dispute.Payments) == 0 {
		return "", &errs.WebhookIntentNotFoundError{PaymentID: "of dispute " + disputeID}
	}
	return string(dispute.Payments[0]), nil
}

func (p *Provider) fetchPayment(ctx context.Context, accessToken, paymentID string, attrs ...any) (*mpPaymentResponse, error) {
	var mpResp mpPaymentResponse
	var mpErr map[string]any
	resp, err := p.httpClient.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+accessToken).
		SetResult(&mpResp).
		SetResultError(&mpErr).
		Get(p.APIURL + "/v1/payments/" + url.PathEscape(paymentID))
	if err != nil {
		return nil, fmt.Errorf("%w: mercadopago fetch payment request: %w", errs.ErrProviderRequestFailed, err)
	}
	if resp.IsStatusFailure() {
		return nil, mapMPError(ctx, "fetch payment", resp.StatusCode(), resp.ResultError(),
			append(attrs, slog.String("payment_id", paymentID))...)
	}
	return &mpResp, nil
}
