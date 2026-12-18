package models

// CheckoutPaymentMethod is one of the values the spec's CheckoutPaymentMethod enum allows.
type CheckoutPaymentMethod string

const (
	CheckoutPaymentMethodPix        CheckoutPaymentMethod = "pix"
	CheckoutPaymentMethodCreditCard CheckoutPaymentMethod = "credit_card"
	CheckoutPaymentMethodDebitCard  CheckoutPaymentMethod = "debit_card"
)

// Valid reports whether c is one of CheckoutPaymentMethod's values: request validation
// refuses any other before the operation runs.
func (c CheckoutPaymentMethod) Valid() bool {
	switch c {
	case "pix", "credit_card", "debit_card":
		return true
	}
	return false
}

// Values are CheckoutPaymentMethod's values, in the spec's order.
func (CheckoutPaymentMethod) Values() []string { return []string{"pix", "credit_card", "debit_card"} }
