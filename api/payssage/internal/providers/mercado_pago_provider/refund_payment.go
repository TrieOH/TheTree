package mercado_pago_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"lib/telemetry"
	"log/slog"
	"math"
	"payssage/errs"
	"payssage/models"
	"strconv"
)

// Refund fully reverses an approved MercadoPago payment (full refund only —
// no amount, v1). The intent's Status stays `succeeded` on success: the
// payment.refunded webhook is what flips it (webhook-only confirmation,
// mirroring approval, D3). The refund id/status lands in provider_data for
// observability (and for the fee-on-refund verification, R1).
func (p *Provider) Refund(ctx context.Context, intent *models.Intent) error {
	var providerData models.MercadoPagoIntentData
	err := json.Unmarshal(intent.ProviderData, &providerData)
	if err != nil {
		return fmt.Errorf("error mapping mercadopago provider data: %w", err)
	}
	if providerData.TransactionID == "" {
		return errs.ErrNoTransactionToRefund
	}

	seller, err := p.sellers.GetByID(ctx, intent.SellerID)
	if err != nil {
		return fmt.Errorf("resolve seller: %w", err)
	}
	if seller.RevokedAt != nil {
		return &errs.SellerRevokedError{SellerID: seller.ID, Op: "refund"}
	}

	var creds models.MercadoPagoCredentials
	err = json.Unmarshal(seller.Credentials, &creds)
	if err != nil {
		return fmt.Errorf("error mapping seller credentials: %w", err)
	}
	if creds.AccessToken == "" {
		return fmt.Errorf("seller %s missing mercadopago access token", seller.ID)
	}

	var mpResp struct {
		ID           int64   `json:"id"`
		Status       string  `json:"status"`
		StatusDetail string  `json:"status_detail"`
		Amount       float64 `json:"amount"`
	}
	var mpErr map[string]any

	// MP requires X-Idempotency-Key on refunds (4292 otherwise). The key is
	// the intent's, so a retried or repeated refund of the same payment is
	// answered with the first one instead of being applied twice.
	resp, err := p.postIdempotent(ctx, creds.AccessToken, refundIdempotencyKey(intent.ID.String()),
		"https://api.mercadopago.com/v1/payments/"+providerData.TransactionID+"/refunds", map[string]any{}, &mpResp, &mpErr)
	if err != nil {
		return fmt.Errorf("%w: mercadopago refund payment request: %w", errs.ErrProviderRequestFailed, err)
	}

	if resp.IsStatusFailure() {
		return mapMPError(ctx, "refund payment", resp.StatusCode(), resp.ResultError(),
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

	// The refund POST returns the refund object; the payment itself is still
	// `approved` until MP processes it (the payment.refunded webhook follows).
	refundID := strconv.FormatInt(mpResp.ID, 10)
	providerData.RefundID = &refundID
	if mpResp.Status != "" {
		status := mpResp.Status
		providerData.RefundStatus = &status
	}
	if mpResp.StatusDetail != "" {
		detail := mpResp.StatusDetail
		providerData.RefundStatusDetail = &detail
	}
	if mpResp.Amount != 0 {
		cents := int64(math.Round(mpResp.Amount * 100))
		providerData.RefundAmountCents = &cents
	}

	providerDataBytes, err := json.Marshal(&providerData)
	if err != nil {
		return fmt.Errorf("marshal provider data: %w", err)
	}
	intent.ProviderData = providerDataBytes
	// Intent status intentionally untouched — the webhook confirms (D3/D-2).

	return nil
}
