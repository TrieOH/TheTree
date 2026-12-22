package authz

import (
	"testing"
	"uuid"

	"wspr/errs"
	"wspr/models"
	"wspr/ports"

	"github.com/ovechkin-dm/mockio/v2/mock"
	"github.com/stretchr/testify/require"
)

func TestEnvironmentChecksTheRole(t *testing.T) {
	caller := Caller{OwnerID: uuid.New(), Handle: "sophia"}
	ref := models.EnvironmentRef{Owner: "other", Project: "shop", Environment: "prod"}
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
		ctrl := mock.NewMockController(t)
		repo := mock.Mock[ports.ProjectRepo](ctrl)
		_ = mock.When(repo.GetEnvironment(mock.AnyContext(), mock.Equal(caller.OwnerID), mock.Equal(ref))).
			ThenReturn(&models.Environment{Role: tc.has}, nil)

		_, err := New(repo).Environment(WithCaller(t.Context(), caller), ref, tc.needed)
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
