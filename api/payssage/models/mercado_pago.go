package models

import (
	"encoding/json"
	"time"
)

type MercadoPagoCredentials struct {
	PublicKey      string `json:"public_key"`
	AccessToken    string `json:"access_token"`
	RefreshToken   string `json:"refresh_token"`
	ProviderUserID int    `json:"provider_user_id"`
	// ExpiresAt is when AccessToken expires; nil for credentials saved
	// before it was tracked.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type MercadoPagoIntentData struct {
	OrderID                 string          `json:"order_id"`
	OrderStatus             string          `json:"order_status"`
	OrderStatusDetail       string          `json:"order_status_detail"`
	TransactionID           string          `json:"transaction_id"`
	TransactionStatus       string          `json:"transaction_status"`
	TransactionStatusDetail string          `json:"transaction_status_detail"`
	PaymentMethodID         string          `json:"payment_method_id"`
	PaymentMethodType       string          `json:"payment_method_type"`
	PixQRCode               string          `json:"pix_qr_code,omitempty"`
	PixQRCodeB64            string          `json:"pix_qr_code_base64,omitempty"`
	SandboxURL              string          `json:"sandbox_url,omitempty"`
	FeeDetails              json.RawMessage `json:"fee_details,omitempty"`
	NetReceivedAmountCents  *int64          `json:"net_received_amount_cents,omitempty"`
	MoneyReleaseDate        *string         `json:"money_release_date,omitempty"`
	MoneyReleaseStatus      *string         `json:"money_release_status,omitempty"`
	RefundID                *string         `json:"refund_id,omitempty"`
	RefundStatus            *string         `json:"refund_status,omitempty"`
	RefundStatusDetail      *string         `json:"refund_status_detail,omitempty"`
	RefundAmountCents       *int64          `json:"refund_amount_cents,omitempty"`
}

type Payer struct {
	Email          string  `json:"email"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	DocumentType   *string `json:"document_type"`
	DocumentNumber *string `json:"document_number"`
}

type MercadoPagoCheckoutData struct {
	Payer                Payer  `json:"payer"`
	Installments         int    `json:"installments"`
	IdentificationNumber string `json:"identification_number"`
	IdentificationType   string `json:"identification_type"`
	MPSellerToken        string `json:"mp_seller_token"`
	MPMarketplaceFeeBPS  int    `json:"mp_marketplace_fee_bps"`
	MPPaymentMethodID    string `json:"mp_payment_method_id"`
	MPPaymentMethodType  string `json:"mp_payment_method_type"`
	MPCardToken          string `json:"mp_card_token"`
}
