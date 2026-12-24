package mercado_pago_provider

import (
	"testing"

	"payssage/models"
)

// Apps show these to the buyer, so a code only becomes a specific reason when
// it means that reason.
func TestMapStatusDetail(t *testing.T) {
	for code, want := range map[string]models.IntentStatusDetail{
		"cc_rejected_insufficient_amount":      models.StatusDetailInsufficientFunds,
		"cc_rejected_high_risk":                models.StatusDetailHighRisk,
		"cc_rejected_bad_filled_date":          models.StatusDetailInvalidCard,
		"cc_rejected_card_disabled":            models.StatusDetailCardDisabled,
		"cc_rejected_bad_filled_security_code": models.StatusDetailInvalidSecurityCode,
		"pending_contingency":                  models.StatusDetailPendingReview,
		"cc_rejected_card_error":               models.StatusDetailOther,
		"cc_rejected_call_for_authorize":       models.StatusDetailOther,
		"a_code_added_later":                   models.StatusDetailOther,
	} {
		got := (&Provider{}).MapStatusDetail(code)
		if got == nil || *got != want {
			t.Errorf("%s: got %v, want %s", code, got, want)
		}
	}
	if got := (&Provider{}).MapStatusDetail(""); got != nil {
		t.Errorf("no code: got %s, want none", *got)
	}
}
