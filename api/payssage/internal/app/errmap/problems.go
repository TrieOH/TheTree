// Package errmap is Payssage's problem switch (ADR-0019). It sits apart
// from internal/app, which wires the features, so a feature's tests can
// check what status an error answers with without an import cycle.
package errmap

import (
	"errors"
	"net/http"
	"payssage/models"

	"payssage/gen/problems"

	fp "github.com/MintzyG/problematic"
)

// Problem maps typed errors that carry problem fields (ADR-0019), returning
// nil for errors handled directly by problems.Mapper.
func Problem(err error) *fp.Problem {
	var (
		provider     *models.ProviderError
		revoked      *models.SellerRevokedError
		missingParam *models.MissingParamError
	)
	switch {
	case errors.As(err, &provider):
		return providerProblem(provider)
	case errors.As(err, &revoked) && revoked.Op == "checkout":
		return problems.SellerRevokedCheckout(revoked.Error(), revoked.SellerID)
	case errors.As(err, &revoked):
		return problems.SellerRevoked(revoked.Error(), revoked.SellerID)
	case errors.As(err, &missingParam):
		return problems.Validation(missingParam.Error())
	}
	return nil
}

func providerProblem(e *models.ProviderError) *fp.Problem {
	detail := e.Error()
	switch {
	case e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden:
		return problems.ProviderUnauthorized(detail, e.Provider, e.Reason)
	case e.Status == http.StatusNotFound:
		return problems.ProviderNotFound(detail, e.Provider, e.Reason)
	case e.Status == http.StatusConflict:
		return problems.ProviderConflict(detail, e.Provider, e.Reason)
	case e.Status == http.StatusTooManyRequests:
		return problems.ProviderRateLimited(detail, e.Provider, e.Reason)
	case e.Status >= http.StatusInternalServerError:
		return problems.ProviderUnavailable(detail, e.Provider, e.Reason)
	default:
		return problems.ProviderRejected(detail, e.Provider, e.Reason)
	}
}
