package mercado_pago_provider

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/internal/providers/mercado_pago"
	"payssage/models"
	"time"

	"github.com/TrieOH/ts/kit/telemetry"
)

func (p *Provider) Checkout(ctx context.Context, intent *models.Intent, providerCheckoutData json.RawMessage) error {
	checkoutData, err := mercado_pago.ParseCheckoutData(providerCheckoutData)
	if err != nil {
		return err
	}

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

	isPix := checkoutData.PaymentMethodID == "pix"

	body := map[string]any{
		"transaction_amount":   json.Number(formatAmount(intent.AmountCents)),
		"application_fee":      json.Number(formatAmount(intent.FeeCents)),
		"payment_method_id":    checkoutData.PaymentMethodID,
		"external_reference":   intent.ID.String(),
		"statement_descriptor": cmp.Or(checkoutData.StatementDescriptor, "payssage"),
		"description":          paymentDescription(checkoutData.AdditionalInfo),
		"payer": map[string]any{
			"email": checkoutData.Payer.Email,
			"identification": map[string]any{
				"type":   checkoutData.Payer.IdentificationType,
				"number": checkoutData.Payer.IdentificationNumber,
			},
		},
		"additional_info": buildAdditionalInfo(checkoutData.AdditionalInfo, intent.AmountCents),
	}

	if isPix {
		if intent.ExpiresAt != nil {
			loc := time.FixedZone("BRT", -3*60*60)
			body["date_of_expiration"] = intent.ExpiresAt.In(loc).Format("2006-01-02T15:04:05.000-07:00")
		}
	} else {
		body["installments"] = checkoutData.Installments
		body["token"] = checkoutData.Token
		if checkoutData.IssuerID != "" {
			body["issuer_id"] = checkoutData.IssuerID
		}
	}

	var mpResp mpPaymentResponse
	var mpErr map[string]any

	resp, err := p.postIdempotent(ctx, accessToken, checkoutIdempotencyKey(intent.ID.String()),
		p.cfg.MpAPIURL+"/v1/payments", body, &mpResp, &mpErr)
	if err != nil {
		return fmt.Errorf("%w: mercadopago create payment request: %w", errs.ErrProviderRequestFailed, err)
	}

	if resp.IsStatusFailure() {
		return mapMPError(ctx, "create payment", resp.StatusCode(), resp.ResultError(),
			slog.String("intent_id", intent.ID.String()),
			slog.String("payment_method", checkoutData.PaymentMethodID),
			slog.Int64("amount_cents", intent.AmountCents),
		)
	}

	telemetry.Log().InfoContext(ctx, "MP payment created",
		slog.String("intent_id", intent.ID.String()),
		slog.Int64("payment_id", mpResp.ID),
		slog.String("status", mpResp.Status),
		slog.String("status_detail", mpResp.StatusDetail),
		slog.String("payment_method", checkoutData.PaymentMethodID),
		slog.Int64("amount_cents", intent.AmountCents),
	)

	return p.apply(intent, &mpResp)
}
