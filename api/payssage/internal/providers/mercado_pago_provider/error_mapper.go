package mercado_pago_provider

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"payssage/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

type mpErrorCause struct {
	Code        int    `json:"code"`
	Description string `json:"description"`
	Data        string `json:"data,omitempty"`
}

type mpErrorBody struct {
	Message string         `json:"message"`
	Error   string         `json:"error"`
	Status  int            `json:"status"`
	Cause   []mpErrorCause `json:"cause"`
}

// knownMPErrorCodes maps MercadoPago's internal cause codes to a stable,
// actionable message for callers/support. Extend as new codes are hit in
// production — check CauseCode on logged models.ProviderError values.
var knownMPErrorCodes = map[int]string{
	2067:  "the buyer's CPF or CNPJ doesn't exist; ask them to check it",
	3003:  "the card token was already used or expired; load the card form again",
	13253: "seller is not eligible for Pix: no active Pix key registered on their MercadoPago account",
}

// knownMPErrors are the ones MercadoPago names in words, in error or message.
// Not recorded: this one is from the docs of its other refund endpoints.
var knownMPErrors = map[string]string{
	"insufficient_money_for_refund": "the seller doesn't have enough money on MercadoPago for this refund",
}

// mapMPError converts a MercadoPago error response into an models.ProviderError
// (mapped to a problem by internal/app/errmap). Logs error metadata only —
// never the raw body, because MP echoes payer PII back.
func mapMPError(ctx context.Context, op string, statusCode int, resultErr any, attrs ...any) error {
	var body mpErrorBody
	raw, err := json.Marshal(resultErr)
	if err == nil {
		_ = json.Unmarshal(raw, &body)
	}

	msg := body.Message
	if msg == "" {
		msg = "mercadopago request failed"
	}

	perr := &models.ProviderError{
		Provider: "mercadopago",
		Status:   statusCode,
		Message:  msg,
		Code:     body.Error,
	}
	perr.Reason = cmp.Or(knownMPErrors[body.Error], knownMPErrors[body.Message])
	if len(body.Cause) > 0 {
		cause := body.Cause[0]
		perr.CauseCode = cause.Code
		perr.CauseDescription = cause.Description
		perr.Reason = cmp.Or(perr.Reason, knownMPErrorCodes[cause.Code])
	}
	telemetry.Log().WarnContext(ctx, "MP "+op+" failed", append(attrs,
		slog.Int("status", statusCode),
		slog.String("mp_error", perr.Code),
		slog.String("mp_message", perr.Message),
		slog.Int("mp_cause_code", perr.CauseCode),
	)...)
	return perr
}
