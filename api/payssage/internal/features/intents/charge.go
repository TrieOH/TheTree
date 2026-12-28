package intents

import (
	"payssage/gen/errs"
	"payssage/models"
)

// chargeOf reads what the app wants to charge.
func chargeOf(req models.CheckoutRequest) (*models.Charge, error) {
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
