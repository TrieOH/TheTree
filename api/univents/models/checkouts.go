package models

type CheckoutPaymentMethod string

const (
	CheckoutPaymentMethodPix        CheckoutPaymentMethod = "pix"
	CheckoutPaymentMethodCreditCard CheckoutPaymentMethod = "credit_card"
	CheckoutPaymentMethodDebitCard  CheckoutPaymentMethod = "debit_card"
)
