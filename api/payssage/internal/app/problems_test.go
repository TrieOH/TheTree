package app

import (
	"net/http"
	"testing"
	"uuid"

	"payssage/gen/problems"
	"payssage/models"
)

// TestDataDependentStatuses — a provider's answer and a revoked seller map
// by what they carry.
func TestDataDependentStatuses(t *testing.T) {
	m := problems.Mapper(Problem)
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"provider outage", &models.ProviderError{Provider: "mercadopago", Status: 503}, http.StatusBadGateway},
		{"provider rejects", &models.ProviderError{Provider: "mercadopago", Status: 400}, http.StatusBadRequest},
		{"provider auth", &models.ProviderError{Provider: "mercadopago", Status: 403}, http.StatusUnauthorized},
		{"revoked at checkout", &models.SellerRevokedError{SellerID: uuid.New(), Op: "checkout"}, http.StatusForbidden},
		{"revoked at refund", &models.SellerRevokedError{SellerID: uuid.New(), Op: "refund"}, http.StatusConflict},
	}
	for _, tc := range cases {
		if got := m(tc.err).Status; got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}
