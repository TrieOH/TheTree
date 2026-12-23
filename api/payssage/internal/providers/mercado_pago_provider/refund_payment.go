package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"payssage/errs"
	"payssage/models"
	"strconv"

	"github.com/TrieOH/ts/kit/telemetry"
)

// Refund initiates a full refund of an approved MercadoPago payment and
// returns a provider_data JSON patch with the refund metadata. It does not
// change intent.Status; the payment.refunded webhook confirms the refund.
func (p *Provider) Refund(ctx context.Context, intent *models.Intent) (json.RawMessage, error) {
	var providerData models.MercadoPagoIntentData
	err := json.Unmarshal(intent.ProviderData, &providerData)
	if err != nil {
		return nil, fmt.Errorf("error mapping mercadopago provider data: %w", err)
	}
	if providerData.TransactionID == "" {
		return nil, errs.ErrNoTransactionToRefund
	}

	seller, err := p.sellers.GetByID(ctx, intent.SellerID)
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

	var mpResp struct {
		ID           int64   `json:"id"`
		Status       string  `json:"status"`
		StatusDetail string  `json:"status_detail"`
		Amount       float64 `json:"amount"`
	}
	var mpErr map[string]any

	// MP requires X-Idempotency-Key on refunds (error 4292 otherwise).
	resp, err := p.postIdempotent(ctx, accessToken, refundIdempotencyKey(intent.ID.String()),
		p.cfg.MpAPIURL+"/v1/payments/"+providerData.TransactionID+"/refunds", map[string]any{}, &mpResp, &mpErr)
	if err != nil {
		return nil, fmt.Errorf("%w: mercadopago refund payment request: %w", errs.ErrProviderRequestFailed, err)
	}

	if resp.IsStatusFailure() {
		return nil, mapMPError(ctx, "refund payment", resp.StatusCode(), resp.ResultError(),
			slog.String("intent_id", intent.ID.String()),
			slog.String("payment_id", providerData.TransactionID),
		)
	}

	telemetry.Log().InfoContext(ctx, "MP refund created",
		slog.String("intent_id", intent.ID.String()),
		slog.String("payment_id", providerData.TransactionID),
		slog.Int64("refund_id", mpResp.ID),
		slog.String("status", mpResp.Status),
		slog.String("status_detail", mpResp.StatusDetail),
		slog.Float64("amount", mpResp.Amount),
	)

	refund := map[string]any{"refund_id": strconv.FormatInt(mpResp.ID, 10)}
	if mpResp.Status != "" {
		refund["refund_status"] = mpResp.Status
	}
	if mpResp.StatusDetail != "" {
		refund["refund_status_detail"] = mpResp.StatusDetail
	}
	if mpResp.Amount != 0 {
		refund["refund_amount_cents"] = int64(math.Round(mpResp.Amount * 100))
	}

	patch, err := json.Marshal(refund)
	if err != nil {
		return nil, fmt.Errorf("marshal refund data: %w", err)
	}
	return patch, nil
}
