package models

// @ How the buyer intends to pay. `pix` has no tokenization;
// @ `credit_card`/`debit_card` carry a MercadoPago card token from the front's
// @ SDK tokenization.
type CheckoutPaymentMethod string

const (
	CheckoutPaymentMethodPix        CheckoutPaymentMethod = "pix"
	CheckoutPaymentMethodCreditCard CheckoutPaymentMethod = "credit_card"
	CheckoutPaymentMethodDebitCard  CheckoutPaymentMethod = "debit_card"
)

// Valid and Values are for request validation (kit/validator), which refuses
// any other method before the operation runs.
func (c CheckoutPaymentMethod) Valid() bool {
	switch c {
	case "pix", "credit_card", "debit_card":
		return true
	}
	return false
}

func (CheckoutPaymentMethod) Values() []string { return []string{"pix", "credit_card", "debit_card"} }
