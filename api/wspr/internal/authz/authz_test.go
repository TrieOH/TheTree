package authz

import (
	"testing"

	"wspr/errs"
	"wspr/models"

	"github.com/stretchr/testify/require"
)

func TestEnvironmentChecksTheRole(t *testing.T) {
	for _, tc := range []struct {
		has, needed models.Role
		allowed     bool
	}{
		{models.RoleRead, models.RoleRead, true},
		{models.RoleRead, models.RoleWrite, false},
		{models.RoleWrite, models.RoleManage, false},
		{models.RoleManage, models.RoleWrite, true},
		{"", models.RoleRead, false},
	} {
		_, err := withRole(&models.Environment{Role: tc.has}, tc.needed)
		if tc.allowed {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, errs.ErrInsufficientRole, "%q for %q", tc.has, tc.needed)
		}
	}
}

func TestNoCallerIsRefused(t *testing.T) {
	_, err := CallerFrom(t.Context())
	require.ErrorIs(t, err, errs.ErrInvalidToken)
	_, err = CallerFrom(WithCaller(t.Context(), Caller{}))
	require.ErrorIs(t, err, errs.ErrInvalidToken)
}
