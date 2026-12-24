package mercado_pago_provider

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"payssage/models"
)

// mpPaymentResponse is the subset of MercadoPago's /v1/payments response
// shared by checkout (POST) and webhook re-sync (GET).
type mpPaymentResponse struct {
	ID                 int64           `json:"id"`
	Status             string          `json:"status"`
	StatusDetail       string          `json:"status_detail"`
	DateApproved       *time.Time      `json:"date_approved"`
	ExternalReference  string          `json:"external_reference"`
	TransactionAmount  float64         `json:"transaction_amount"`
	PaymentMethodID    string          `json:"payment_method_id"`
	FeeDetails         json.RawMessage `json:"fee_details"`
	ChargesDetails     []mpCharge      `json:"charges_details"`
	Refunds            []mpRefund      `json:"refunds"`
	MoneyReleaseDate   string          `json:"money_release_date"`
	MoneyReleaseStatus string          `json:"money_release_status"`
	DateOfExpiration   *time.Time      `json:"date_of_expiration"`
	ThreeDSInfo        struct {
		ExternalResourceURL string `json:"external_resource_url"`
		CReq                string `json:"creq"`
	} `json:"three_ds_info"`
	TransactionDetails struct {
		NetReceivedAmount   float64 `json:"net_received_amount"`
		ExternalResourceURL string  `json:"external_resource_url"`
	} `json:"transaction_details"`
	PointOfInteraction struct {
		TransactionData struct {
			QRCode       string `json:"qr_code"`
			QRCodeBase64 string `json:"qr_code_base64"`
			TicketURL    string `json:"ticket_url"`
		} `json:"transaction_data"`
	} `json:"point_of_interaction"`
}

// mpCharge is one fee of a payment. What goes to the marketplace_owner is our
// cut, and this is the only place that tells what was really paid:
// fee_details lists the whole cut even after a refund.
type mpCharge struct {
	ID       string `json:"id"`
	Accounts struct {
		To string `json:"to"`
	} `json:"accounts"`
	Amounts struct {
		Original float64 `json:"original"`
		Refunded float64 `json:"refunded"`
	} `json:"amounts"`
}

type mpRefund struct {
	ID     int64   `json:"id"`
	Status string  `json:"status"`
	Amount float64 `json:"amount"`
	// ChargesDetails says how much of each fee went back with this refund.
	ChargesDetails []struct {
		ID     string  `json:"id"`
		Amount float64 `json:"amount"`
	} `json:"charges_details"`
}

// apply copies a payment, as MercadoPago tells it, onto its intent.
func (p *Provider) apply(intent *models.Intent, resp *mpPaymentResponse) error {
	var data models.MercadoPagoIntentData
	if len(intent.ProviderData) > 0 {
		err := json.Unmarshal(intent.ProviderData, &data)
		if err != nil {
			return fmt.Errorf("read provider data: %w", err)
		}
	}
	id := strconv.FormatInt(resp.ID, 10)
	data.OrderID, data.TransactionID = cmp.Or(data.OrderID, id), cmp.Or(data.TransactionID, id)
	data.OrderStatus, data.OrderStatusDetail = resp.Status, resp.StatusDetail
	data.PaymentMethodID = cmp.Or(resp.PaymentMethodID, data.PaymentMethodID)
	if data.PaymentMethodID == "pix" {
		data.PaymentMethodType = "bank_transfer"
		data.PixQRCode = cmp.Or(resp.PointOfInteraction.TransactionData.QRCode, data.PixQRCode)
		data.PixQRCodeB64 = cmp.Or(resp.PointOfInteraction.TransactionData.QRCodeBase64, data.PixQRCodeB64)
	}
	setToShow(intent, resp, &data)
	if p.app.Sandbox {
		data.SandboxURL = cmp.Or(resp.PointOfInteraction.TransactionData.TicketURL, resp.TransactionDetails.ExternalResourceURL, data.SandboxURL)
	}
	if len(resp.FeeDetails) > 0 && string(resp.FeeDetails) != "null" {
		data.FeeDetails = resp.FeeDetails
	}
	if resp.TransactionDetails.NetReceivedAmount != 0 {
		data.NetReceivedAmountCents = new(cents(resp.TransactionDetails.NetReceivedAmount))
	}
	if resp.MoneyReleaseDate != "" {
		data.MoneyReleaseDate = &resp.MoneyReleaseDate
	}
	if resp.MoneyReleaseStatus != "" {
		data.MoneyReleaseStatus = &resp.MoneyReleaseStatus
	}
	if n := len(resp.Refunds); n > 0 {
		last := resp.Refunds[n-1]
		data.RefundID, data.RefundStatus = new(strconv.FormatInt(last.ID, 10)), &last.Status
		data.RefundAmountCents = new(cents(last.Amount))
	}
	raw, err := json.Marshal(&data)
	if err != nil {
		return fmt.Errorf("marshal provider data: %w", err)
	}

	intent.ProviderData = raw
	intent.PaidAt = resp.DateApproved
	intent.Status = p.NormalizeStatus(resp.Status)
	intent.StatusDetail = p.MapStatusDetail(resp.StatusDetail)
	intent.ProviderDispute = disputeOf(resp)
	if intent.ProviderDispute != nil && intent.ProviderDispute.Status == models.DisputeStatusLost {
		intent.Status = models.IntentStatusChargedBack
	}
	if intent.Status == models.IntentStatusSucceeded || intent.Status == models.IntentStatusRefunded {
		var received, refunded int64
		var cut string // the ID of our cut's charge
		for _, c := range resp.ChargesDetails {
			if c.Accounts.To == "marketplace_owner" {
				cut = c.ID
				received += cents(c.Amounts.Original)
				refunded += cents(c.Amounts.Refunded)
			}
		}
		intent.FeeReceivedCents, intent.FeeRefundedCents = &received, refunded
		intent.ProviderRefunds = providerRefunds(resp.Refunds, cut)
	}
	return nil
}

// disputeOf reads the dispute from the payment, or nil. MercadoPago shows one
// at a time there, without an ID of its own.
func disputeOf(resp *mpPaymentResponse) *models.Dispute {
	if resp.Status != "charged_back" {
		return nil
	}
	status := map[string]models.DisputeStatus{
		"settled": models.DisputeStatusLost, "reimbursed": models.DisputeStatusWon,
	}[resp.StatusDetail]
	return &models.Dispute{
		ProviderDisputeID: strconv.FormatInt(resp.ID, 10), AmountCents: cents(resp.TransactionAmount),
		Status: cmp.Or(status, models.DisputeStatusOpened), Reason: resp.StatusDetail,
	}
}

func providerRefunds(listed []mpRefund, cut string) []models.ProviderRefund {
	refunds := make([]models.ProviderRefund, 0, len(listed))
	for _, r := range listed {
		if r.Status != "approved" {
			continue
		}
		refund := models.ProviderRefund{ID: strconv.FormatInt(r.ID, 10), AmountCents: cents(r.Amount)}
		for _, c := range r.ChargesDetails {
			if c.ID == cut {
				refund.FeeCents += cents(c.Amount)
			}
		}
		refunds = append(refunds, refund)
	}
	return refunds
}

// setToShow says what the buyer has to see now: the Pix to pay, or the bank's
// page. Once the payment moves on there is nothing.
func setToShow(intent *models.Intent, resp *mpPaymentResponse, data *models.MercadoPagoIntentData) {
	asked := intent.NextAction
	intent.Pix, intent.NextAction = nil, nil
	if resp.Status != "pending" {
		return
	}
	if data.PixQRCode != "" {
		intent.Pix = &models.Pix{QRCode: data.PixQRCode, QRCodeBase64: data.PixQRCodeB64, ExpiresAt: resp.DateOfExpiration}
	}
	if resp.StatusDetail == "pending_challenge" {
		intent.NextAction = asked // only the first answer has the page
		if info := resp.ThreeDSInfo; info.ExternalResourceURL != "" {
			intent.NextAction = &models.NextAction{
				Type: models.NextActionThreeDSecure, URL: info.ExternalResourceURL, Data: map[string]string{"creq": info.CReq},
			}
		}
	}
}

func cents(reais float64) int64 { return int64(math.Round(reais * 100)) }
