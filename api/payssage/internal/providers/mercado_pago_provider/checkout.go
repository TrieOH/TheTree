package mercado_pago_provider

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/models"
	"time"

	"github.com/TrieOH/ts/kit/telemetry"
)

func (p *Provider) Checkout(ctx context.Context, intent *models.Intent, charge *models.Charge) error {
	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.sandbox)
	if err != nil {
		return fmt.Errorf("resolve seller: %w", err)
	}
	if seller.RevokedAt != nil {
		return &errs.SellerRevokedError{SellerID: seller.ID, Op: "checkout"}
	}
	if seller.Provider != "mercadopago" {
		return &errs.SellerProviderMismatchError{SellerID: seller.ID, Provider: seller.Provider}
	}

	accessToken, err := p.sellerAccessToken(ctx, seller)
	if err != nil {
		return err
	}
	if accessToken == "" {
		return fmt.Errorf("seller %s missing mercadopago access token", seller.ID)
	}

	body := paymentBody(intent, charge)
	var headers map[string]string
	if charge.MercadoPago != nil && charge.MercadoPago.DeviceID != "" {
		headers = map[string]string{"X-meli-session-id": charge.MercadoPago.DeviceID}
	}
	var mpResp mpPaymentResponse
	var mpErr map[string]any

	resp, err := p.postIdempotent(ctx, accessToken, checkoutIdempotencyKey(intent.ID.String()),
		p.cfg.MpAPIURL+"/v1/payments", headers, body, &mpResp, &mpErr)
	if err != nil {
		return fmt.Errorf("%w: mercadopago create payment request: %w", errs.ErrProviderRequestFailed, err)
	}

	if resp.IsStatusFailure() {
		return mapMPError(ctx, "create payment", resp.StatusCode(), resp.ResultError(),
			slog.String("intent_id", intent.ID.String()),
			slog.String("payment_method", string(charge.Method)),
			slog.Int64("amount_cents", intent.AmountCents),
		)
	}

	telemetry.Log().InfoContext(ctx, "MP payment created",
		slog.String("intent_id", intent.ID.String()),
		slog.Int64("payment_id", mpResp.ID),
		slog.String("status", mpResp.Status),
		slog.String("status_detail", mpResp.StatusDetail),
		slog.String("payment_method", string(charge.Method)),
		slog.Int64("amount_cents", intent.AmountCents),
	)

	return p.apply(intent, &mpResp)
}

// paymentBody is a charge in MercadoPago's words.
func paymentBody(intent *models.Intent, charge *models.Charge) map[string]any {
	buyer := &charge.Buyer
	payer := map[string]any{
		"email":          buyer.Email,
		"identification": map[string]any{"type": buyer.DocumentType(), "number": buyer.DocumentDigits()},
	}
	if buyer.Name != "" {
		payer["first_name"], payer["last_name"] = buyer.FirstName(), buyer.LastName()
	}
	body := map[string]any{
		"transaction_amount":   json.Number(formatAmount(intent.AmountCents)),
		"application_fee":      json.Number(formatAmount(intent.FeeCents)),
		"payment_method_id":    "pix",
		"external_reference":   intent.ID.String(),
		"statement_descriptor": cmp.Or(charge.Statement, "payssage"),
		"description":          paymentDescription(charge.Items),
		"payer":                payer,
		"additional_info":      additionalInfo(charge, intent.AmountCents),
	}
	if charge.Method == models.PaymentMethodPix {
		if intent.ExpiresAt != nil {
			loc := time.FixedZone("BRT", -3*60*60)
			body["date_of_expiration"] = intent.ExpiresAt.In(loc).Format("2006-01-02T15:04:05.000-07:00")
		}
		return body
	}
	body["payment_method_id"], body["token"] = charge.Card.Brand, charge.Card.Token
	body["installments"] = max(charge.Card.Installments, 1)
	if charge.MercadoPago != nil && charge.MercadoPago.IssuerID != "" {
		body["issuer_id"] = charge.MercadoPago.IssuerID
	}
	if charge.Card.ThreeDSecure {
		body["three_d_secure_mode"] = "optional"
	}
	return body
}
