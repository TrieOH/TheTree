package mercado_pago_provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"payssage/models"
	"strings"

	"payssage/gen/errs"
)

// VerifySignature checks MercadoPago's HMAC-SHA256 x-signature header
// ("ts=<unix>,v1=<hex>") against the manifest
// "id:<data.id>;request-id:<x-request-id>;ts:<ts>;". MercadoPago signs these
// metadata fields rather than the request body.
func (p *Provider) VerifySignature(_ context.Context, r *http.Request, _ []byte) error {
	signatureHeader := r.Header.Get("x-signature")
	if signatureHeader == "" {
		return &models.MissingParamError{In: "header", Name: "x-signature"}
	}
	requestID := r.Header.Get("x-request-id")
	if requestID == "" {
		return &models.MissingParamError{In: "header", Name: "x-request-id"}
	}
	dataID := r.URL.Query().Get("data.id")
	if dataID == "" {
		return &models.MissingParamError{In: "query", Name: "data.id"}
	}

	var signatureTimestamp, providedSignature string
	for part := range strings.SplitSeq(signatureHeader, ",") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		fieldName := strings.TrimSpace(kv[0])
		fieldValue := strings.TrimSpace(kv[1])
		switch fieldName {
		case "ts":
			signatureTimestamp = fieldValue
		case "v1":
			providedSignature = fieldValue
		}
	}
	if signatureTimestamp == "" || providedSignature == "" {
		return errs.ErrWebhookSignatureMissing
	}

	// MercadoPago signs the ID in lowercase, whatever the case it is sent in.
	manifest := fmt.Sprintf("id:%s;request-id:%s;ts:%s;", strings.ToLower(dataID), requestID, signatureTimestamp)

	mac := hmac.New(sha256.New, []byte(p.app.WebhookSecret))
	mac.Write([]byte(manifest))
	computedSignature := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(computedSignature), []byte(providedSignature)) {
		return errs.ErrWebhookSignatureMismatch
	}
	return nil
}
