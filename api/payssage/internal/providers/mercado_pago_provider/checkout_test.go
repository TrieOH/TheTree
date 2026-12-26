package mercado_pago_provider

import (
	"uuid"

	"payssage/models"
)

const mpApproved = `{"id": 123456789, "status": "approved", "status_detail": "accredited"}`

func cardCharge() *models.Charge {
	return &models.Charge{
		Method: models.PaymentMethodCard, Buyer: models.Buyer{Email: "buyer@example.com", Document: "12345678901"},
		Card:        &models.Card{Token: "mp_token_123", Brand: "visa", Installments: 3},
		MercadoPago: &models.MercadoPagoExtras{IssuerID: "issuer_banco"},
	}
}

func testIntent(walletID, sellerID uuid.UUID) *models.Intent {
	return &models.Intent{
		ID:          uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		WalletID:    walletID,
		SellerID:    sellerID,
		AmountCents: 100000, // R$ 1000.00
		FeeCents:    5000,
		Currency:    "BRL",
		Provider:    "mercadopago",
	}
}
