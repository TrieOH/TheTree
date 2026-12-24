package mercado_pago

import (
	"encoding/json"
	"fmt"
	"lib/jsonschema"

	"payssage/models"
)

// checkoutData is a payment in MercadoPago's own words, as Univents still
// sends it in checkout_provider_data.
type checkoutData struct {
	Installments        int    `json:"installments"`
	Token               string `json:"token"`
	IssuerID            string `json:"issuer_id"`
	PaymentMethodID     string `json:"payment_method_id"`
	StatementDescriptor string `json:"statement_descriptor"`
	Payer               struct {
		Email                string `json:"email"`
		IdentificationNumber string `json:"identification_number"`
	} `json:"payer"`
	AdditionalInfo struct {
		Items []struct {
			Title          string `json:"title"`
			Quantity       int    `json:"quantity"`
			UnitPriceCents *int64 `json:"unit_price_cents"` // nil: the whole amount
		} `json:"items"`
	} `json:"additional_info"`
}

// ParseCharge reads checkout_provider_data as a neutral charge. It goes away
// with Univents' rework.
func ParseCharge(raw json.RawMessage, amountCents int64) (*models.Charge, error) {
	err := jsonschema.Validate(CheckoutDataSchema, raw)
	if err != nil {
		return nil, fmt.Errorf("mercadopago checkout_data: %w", err)
	}
	var in checkoutData
	err = json.Unmarshal(raw, &in)
	if err != nil {
		return nil, fmt.Errorf("mercadopago checkout_data: unmarshal: %w", err)
	}
	charge := &models.Charge{
		Method:    models.PaymentMethodPix,
		Buyer:     models.Buyer{Email: in.Payer.Email, Document: in.Payer.IdentificationNumber},
		Statement: in.StatementDescriptor,
	}
	if in.PaymentMethodID != "pix" {
		charge.Method = models.PaymentMethodCard
		charge.Card = &models.Card{Token: in.Token, Brand: in.PaymentMethodID, Installments: in.Installments}
		charge.MercadoPago = &models.MercadoPagoExtras{IssuerID: in.IssuerID}
	}
	for _, item := range in.AdditionalInfo.Items {
		price := amountCents
		if item.UnitPriceCents != nil {
			price = *item.UnitPriceCents
		}
		charge.Items = append(charge.Items, models.Item{Name: item.Title, Quantity: item.Quantity, UnitPriceCents: price})
	}
	return charge, nil
}
