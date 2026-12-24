package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"payssage/errs"
	"payssage/models"
	"strconv"

	"github.com/TrieOH/ts/kit/telemetry"
)

// Refund gives back a part of an approved payment, or all of it. Our cut goes
// back in proportion, by itself.
func (p *Provider) Refund(ctx context.Context, intent *models.Intent, refund *models.Refund) (*models.ProviderRefund, error) {
	transactionID := intent.TransactionID()
	if transactionID == "" {
		return nil, errs.ErrNoTransactionToRefund
	}

	seller, err := p.sellers.GetByID(ctx, intent.SellerID, p.sandbox)
	if err != nil {
		return nil, fmt.Errorf("resolve seller: %w", err)
	}
	if seller.RevokedAt != nil {
		return nil, &errs.SellerRevokedError{SellerID: seller.ID, Op: "refund"}
	}

	accessToken, err := p.sellerAccessToken(ctx, seller)
	if err != nil {
		return nil, err
	}
	if accessToken == "" {
		return nil, fmt.Errorf("seller %s missing mercadopago access token", seller.ID)
	}

	var mpResp mpRefund
	var mpErr map[string]any

	body := map[string]any{}
	if refund.AmountCents < intent.AmountCents {
		body["amount"] = json.Number(formatAmount(refund.AmountCents))
	}
	// MP requires X-Idempotency-Key on refunds (error 4292 otherwise).
	resp, err := p.postIdempotent(ctx, accessToken, refund.ID.String(),
		p.cfg.MpAPIURL+"/v1/payments/"+transactionID+"/refunds", nil, body, &mpResp, &mpErr)
	if err != nil {
		return nil, fmt.Errorf("%w: mercadopago refund payment request: %w", errs.ErrProviderRequestFailed, err)
	}

	if resp.IsStatusFailure() {
		return nil, mapMPError(ctx, "refund payment", resp.StatusCode(), resp.ResultError(),
			slog.String("intent_id", intent.ID.String()),
			slog.String("payment_id", transactionID),
		)
	}

	telemetry.Log().InfoContext(ctx, "MP refund created",
		slog.String("intent_id", intent.ID.String()),
		slog.String("payment_id", transactionID),
		slog.Int64("refund_id", mpResp.ID),
		slog.String("status", mpResp.Status),
		slog.Float64("amount", mpResp.Amount),
	)

	// How much of our cut went back is on the payment, read next.
	return &models.ProviderRefund{ID: strconv.FormatInt(mpResp.ID, 10), AmountCents: cents(mpResp.Amount)}, nil
}
