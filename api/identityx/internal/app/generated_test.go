package app

import (
	"testing"

	spec "IdentityX"
	"IdentityX/gen/errs"
	"IdentityX/gen/problems"

	"github.com/TrieOH/ts/kit/backend/backendtest"
)

func TestGenerated(t *testing.T) {
	backendtest.Check(t, backendtest.Generated{
		Spec: spec.OpenAPISpec, Operations: problems.Operations, Errors: problems.Mapper(Problem),
		Constraints: problems.Constraints(), Migrations: "../../db/migrations",
		Unauthorized: []error{
			errs.ErrInvalidToken, errs.ErrMissingKID, errs.ErrInvalidKID, errs.ErrOutdatedToken, errs.ErrSigningKeyRevoked, errs.ErrSigningKeyRetired,
			errs.ErrTokenRevoked, errs.ErrTokenExpired, errs.ErrInvalidAPIKey, errs.ErrAPIKeyExpired,
		},
	})
}
