package intents

import (
	"testing"

	"payssage/internal/openapi"
	"uuid"

	"github.com/TrieOH/ts/kit/validator"
)

// The intents.currency column is CHAR(3): a bad currency or amount has to
// stop at validation with a 400, not fail the insert with a 500.
func TestCreateIntentRequestValidation(t *testing.T) {
	valid := openapi.CreateIntentRequest{AmountCents: 1000, Currency: "BRL", SellerId: uuid.NewV7()}
	err := validator.Validate(valid)
	if err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}

	cases := map[string]func(r *openapi.CreateIntentRequest){
		"4-letter currency": func(r *openapi.CreateIntentRequest) { r.Currency = "BRLX" },
		"unknown currency":  func(r *openapi.CreateIntentRequest) { r.Currency = "XYZ" },
		"negative amount":   func(r *openapi.CreateIntentRequest) { r.AmountCents = -1 },
	}
	for name, mutate := range cases {
		r := valid
		mutate(&r)
		err := validator.Validate(r)
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
