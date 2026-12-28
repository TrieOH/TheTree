package audit_log

import "payssage/models"

// routine are the everyday actions, kept for 6 months. Every other one is
// important, and kept for 5 years.
var routine = []models.AuditAction{
	models.AuditPaymentCreated,
	models.AuditPaymentCancelled,
	models.AuditEndpointTested,
	models.AuditSellerConnecting,
	models.AuditDeliveryResent,
}

// allowed are the only fields whose values are saved. Never list a secret, a
// token, card data, an email, a CPF or a CNPJ.
var allowed = []string{
	"amount_cents", "can_refund", "card_attempt_limit", "default_deadline_minutes", "donations_allowed", "event_types", "fee_bps",
	"from", "name", "notify", "paused", "provider", "refund_id", "refunds_allowed", "role", "sandbox", "to",
}
