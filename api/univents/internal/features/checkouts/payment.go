package checkouts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	payssage "sdk/payssage"
	"univents/gen/errs"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"
)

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

// maxItemName is the longest name Payssage takes for an item.
const maxItemName = 200

// buildIntentRequest is what Payssage is asked to charge. The items let the
// provider's fraud check see what is being bought.
func buildIntentRequest(res *reservation, in models.CreateCheckoutRequest, sellerID uuid.UUID) payssage.CreateIntentRequest {
	req := payssage.CreateIntentRequest{
		SellerID:    sellerID,
		Currency:    currencyBRL,
		AmountCents: res.purchase.TotalCents,
		Method:      payssage.PaymentMethodPix,
		Metadata: map[string]any{
			"purchase_id": res.purchase.ID.String(),
			"edition_id":  res.purchase.EditionID.String(),
		},
		// Metadata copies are kept alongside ExternalID and Group for compatibility.
		ExternalID: new(res.purchase.ID.String()),
		Group:      &payssage.GroupRef{ID: res.purchase.EditionID.String()},
	}
	if in.Payer != nil {
		req.Buyer = &payssage.Buyer{Email: string(in.Payer.Email), Document: in.Payer.IdentificationNumber}
	}
	if *in.PaymentMethod != models.CheckoutPaymentMethodPix {
		req.Method = payssage.PaymentMethodCard
		req.Card = &payssage.Card{Token: *in.CardToken, Brand: *in.PaymentMethodID, Installments: 1}
		if in.Installments != nil {
			req.Card.Installments = *in.Installments
		}
		if in.IssuerID != nil && *in.IssuerID != "" {
			req.MercadoPago = &payssage.MercadoPagoExtras{IssuerID: *in.IssuerID}
		}
	}
	for _, line := range res.lines {
		name := []rune(line.Name)
		req.Items = append(req.Items, payssage.Item{
			ItemID:         new(line.ItemID.String()),
			Name:           string(name[:min(len(name), maxItemName)]),
			Quantity:       line.Quantity,
			UnitPriceCents: line.UnitPrice,
		})
	}
	return req
}

// pixQR is the code a Pix is paid with, nil for a card.
func pixQR(intent *payssage.Intent) (qr, qrBase64 *string) {
	if intent.Pix == nil {
		return nil, nil
	}
	return &intent.Pix.QRCode, &intent.Pix.QRCodeBase64
}

// refund asks Payssage to give back all of a purchase's payment. Payssage
// answers a key it knows with the refund it already made, so the key counts
// the attempts that failed: asking twice at once is one refund, and asking
// again after one failed is another.
func (o *Operations) refund(ctx context.Context, purchase *models.Purchase) error {
	refunds, err := o.Payssage.ListRefunds(ctx, *purchase.PayssageIntentID)
	if err != nil {
		return mapPayssageError(err)
	}
	failed := 0
	for _, r := range refunds {
		if r.Status == payssage.RefundStatusFailed {
			failed++
		}
	}
	refund, err := o.Payssage.CreateRefund(ctx, *purchase.PayssageIntentID, payssage.RefundRequest{
		IdempotencyKey: fmt.Sprintf("purchase-%s-%d", purchase.ID, failed),
	})
	if err != nil {
		return mapPayssageError(err)
	}
	if refund.Status == payssage.RefundStatusFailed {
		return &errs.PaymentRejectedError{Message: refund.Failure}
	}
	return nil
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
