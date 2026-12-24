package mercado_pago_provider

import (
	"encoding/json"
	"math"

	"payssage/models"
)

// mpPaymentResponse is the subset of MercadoPago's /v1/payments response
// shared by checkout (POST) and webhook re-sync (GET).
type mpPaymentResponse struct {
	ID                 int64           `json:"id"`
	Status             string          `json:"status"`
	StatusDetail       string          `json:"status_detail"`
	ExternalReference  string          `json:"external_reference"`
	FeeDetails         json.RawMessage `json:"fee_details"`
	MoneyReleaseDate   string          `json:"money_release_date"`
	MoneyReleaseStatus string          `json:"money_release_status"`
	TransactionDetails struct {
		NetReceivedAmount float64 `json:"net_received_amount"`
	} `json:"transaction_details"`
	PointOfInteraction struct {
		TransactionData struct {
			QRCode       string `json:"qr_code"`
			QRCodeBase64 string `json:"qr_code_base64"`
		} `json:"transaction_data"`
	} `json:"point_of_interaction"`
}

// applySettlement copies MercadoPago's fee and settlement fields onto
// providerData, leaving absent fields nil.
func applySettlement(providerData *models.MercadoPagoIntentData, resp *mpPaymentResponse) {
	if len(resp.FeeDetails) > 0 && string(resp.FeeDetails) != "null" {
		providerData.FeeDetails = resp.FeeDetails
	}
	if resp.TransactionDetails.NetReceivedAmount != 0 {
		cents := new(int64(math.Round(resp.TransactionDetails.NetReceivedAmount * 100)))
		providerData.NetReceivedAmountCents = cents
	}
	if resp.MoneyReleaseDate != "" {
		d := new(resp.MoneyReleaseDate)
		providerData.MoneyReleaseDate = d
	}
	if resp.MoneyReleaseStatus != "" {
		s := new(resp.MoneyReleaseStatus)
		providerData.MoneyReleaseStatus = s
	}
}
