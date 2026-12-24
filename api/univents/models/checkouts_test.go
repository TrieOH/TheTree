package models_test

import (
	"testing"

	"univents/models"

	"github.com/TrieOH/ts/kit/validator"
)

// TestPaymentMethodIsValidated pins that a method the spec doesn't list is
// refused with the request, whatever the cart costs: a free order never looks
// at it.
func TestPaymentMethodIsValidated(t *testing.T) {
	body := models.CreateCheckoutRequest{Items: []models.CheckoutItem{{Quantity: 1}}}
	for method, valid := range map[models.CheckoutPaymentMethod]bool{"pix": true, "credit_card": true, "debit_card": true, "boleto": false} {
		body.PaymentMethod = &method
		err := validator.Validate(&body)
		if (err == nil) != valid {
			t.Errorf("payment_method %q: err = %v, want valid: %v", method, err, valid)
		}
	}
}
