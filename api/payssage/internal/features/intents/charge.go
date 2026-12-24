package intents

import (
	"encoding/json"

	"payssage/errs"
	"payssage/internal/providers/mercado_pago"
	"payssage/models"
)

// chargeOf reads what the app wants to charge, in the neutral format or in
// MercadoPago's, which Univents still sends.
func chargeOf(req models.CheckoutRequest) (*models.Charge, error) {
	if req.CheckoutProviderData != nil {
		if req.Method != nil {
			return nil, errs.ErrTwoPaymentFormats
		}
		raw, err := json.Marshal(req.CheckoutProviderData)
		if err != nil {
			return nil, errs.ErrInvalidCheckoutProviderData
		}
		return mercado_pago.ParseCharge(raw, req.AmountCents)
	}
	if req.Method == nil || req.Buyer == nil {
		return nil, errs.ErrMethodAndBuyerNeeded
	}
	if req.Buyer.DocumentType() == "" {
		return nil, errs.ErrBuyerDocument
	}
	var items []models.Item
	if req.Items != nil {
		items = *req.Items
		if !models.AddUp(items, req.AmountCents) {
			return nil, errs.ErrItemsDontAddUp
		}
	}
	charge := &models.Charge{Items: items, Method: *req.Method, Buyer: *req.Buyer, MercadoPago: req.MercadoPago}
	switch *req.Method {
	case models.PaymentMethodPix:
		if req.Card != nil {
			return nil, errs.ErrCardOnPix
		}
	case models.PaymentMethodCard:
		if req.Card == nil {
			return nil, errs.ErrCardNeeded
		}
		charge.Card = req.Card
	}
	return charge, nil
}
