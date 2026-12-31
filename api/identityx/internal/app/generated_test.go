package app

import (
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/gen/problems"
	"lib/testing/apitest"
)

func TestGenerated(t *testing.T) {
	apitest.Errors{
		Mapper:      problems.Mapper(Problem),
		Constraints: problems.Constraints(),
		Unauthorized: []error{
			errs.ErrInvalidToken, errs.ErrMissingKID, errs.ErrInvalidKID, errs.ErrOutdatedToken, errs.ErrSigningKeyRevoked, errs.ErrSigningKeyRetired,
			errs.ErrTokenRevoked, errs.ErrTokenExpired, errs.ErrInvalidAPIKey, errs.ErrAPIKeyExpired,
		},
	}.Check(t)
}
