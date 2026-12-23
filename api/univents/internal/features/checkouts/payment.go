package checkouts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	payssage "sdk/payssage"
	"univents/errs"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) attachIntent(ctx context.Context, res *reservation, intent *payssage.Intent) error {
	qr, qrB64 := pixQR(intent.ProviderData)
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		updated, err := o.Purchases.AttachIntent(ctx, res.purchase.ID, intent.SellerID, intent.ID, qr, qrB64)
		if err != nil {
			return err
		}
		res.purchase = updated
		return nil
	})
}

// cancelIntentBestEffort attempts to cancel an orphaned intent after a DB
// attachment failure. Failures are logged only (charged cards cannot be
// cancelled).
func (o *Operations) cancelIntentBestEffort(ctx context.Context, intentID uuid.UUID) {
	_, err := o.Payssage.CancelIntent(ctx, intentID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "checkout: best-effort intent cancel failed",
			slog.String("intent_id", intentID.String()),
			telemetry.Err(err))
	}
}

// buildIntentRequest builds the Payssage intent payload, including
// additional_info.items so the provider risk engine sees line items.
func (o *Operations) buildIntentRequest(purchase *models.Purchase, in CheckoutInput, sellerID uuid.UUID, priced []pricedLine) payssage.CreateIntentRequest {
	providerData := map[string]any{
		"payer": map[string]any{
			"email":                 in.Payer.Email,
			"identification_type":   in.Payer.IdentificationType,
			"identification_number": in.Payer.IdentificationNumber,
		},
	}
	switch in.PaymentMethod {
	case models.CheckoutPaymentMethodPix:
		providerData["payment_method_id"] = string(models.CheckoutPaymentMethodPix)
	case models.CheckoutPaymentMethodCreditCard, models.CheckoutPaymentMethodDebitCard:
		installments := 1
		if in.Installments != nil {
			installments = *in.Installments
		}
		providerData["payment_method_id"] = *in.PaymentMethodID
		providerData["token"] = *in.CardToken
		providerData["installments"] = installments
		if in.IssuerID != nil && *in.IssuerID != "" {
			providerData["issuer_id"] = *in.IssuerID
		}
	}

	if len(priced) > 0 {
		items := make([]map[string]any, 0, len(priced))
		for _, pl := range priced {
			items = append(items, map[string]any{
				"title":            pl.Name,
				"quantity":         pl.Line.Quantity,
				"unit_price_cents": pl.UnitPrice,
			})
		}
		providerData["additional_info"] = map[string]any{"items": items}
	}

	return payssage.CreateIntentRequest{
		SellerID:             sellerID,
		Currency:             currencyBRL,
		AmountCents:          purchase.TotalCents,
		CheckoutProviderData: providerData,
		Metadata: map[string]any{
			"purchase_id": purchase.ID.String(),
			"edition_id":  purchase.EditionID.String(),
		},
		// Metadata copies are kept alongside ExternalID/ExternalGroup for compatibility.
		ExternalID:    new(purchase.ID.String()),
		ExternalGroup: new(purchase.EditionID.String()),
	}
}

func pixQR(providerData json.RawMessage) (qr, qrBase64 *string) {
	var d struct {
		PixQRCode       string `json:"pix_qr_code"`
		PixQRCodeBase64 string `json:"pix_qr_code_base64"`
	}
	if len(providerData) == 0 || json.Unmarshal(providerData, &d) != nil {
		return nil, nil
	}
	if d.PixQRCode != "" {
		qr = &d.PixQRCode
	}
	if d.PixQRCodeBase64 != "" {
		qrBase64 = &d.PixQRCodeBase64
	}
	return qr, qrBase64
}

// mapPayssageError converts a provider/API failure into an error the buyer
// can act on: 4xx (rejected card, invalid token...) → a PaymentRejectedError
// with the provider's message; anything else stays an internal error. Without
// this the strict server would turn every payssage failure into a 500.
func mapPayssageError(err error) error {
	var apiErr *payssage.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 {
		return &errs.PaymentRejectedError{Message: apiErr.Message}
	}
	return fmt.Errorf("payment provider error: %w", err)
}
