package admin_test

import (
	"net/http"
	"testing"

	"wspr/gen/errs"
	"wspr/internal/testsetup/api"
	"wspr/models"

	"github.com/stretchr/testify/require"
)

func TestThereIsOnlyOneAdmin(t *testing.T) {
	a := api.New(t)
	ctx := t.Context()

	a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: api.AdminEmail, Password: api.AdminPassword}).
		Problem(http.StatusUnauthorized, "invalid-credentials")
	require.ErrorIs(t, a.Admins.ResetPassword(ctx, api.AdminPassword), errs.ErrNoAdmin)

	_, err := a.Admins.Create(ctx, "admin", api.AdminEmail, api.AdminPassword)
	require.ErrorIs(t, err, errs.ErrHandleReserved)
	_, err = a.Admins.Create(ctx, "sophia", "no-at-sign", api.AdminPassword)
	require.ErrorIs(t, err, errs.ErrInvalidEmail)
	_, err = a.Admins.Create(ctx, "sophia", api.AdminEmail, "short")
	require.ErrorIs(t, err, errs.ErrPasswordTooShort)

	_, err = a.Admins.Create(ctx, "sophia", api.AdminEmail, api.AdminPassword)
	require.NoError(t, err)
	for _, handle := range []string{"second", "sophia"} {
		_, err = a.Admins.Create(ctx, handle, "second@example.com", api.AdminPassword)
		require.ErrorIs(t, err, errs.ErrAdminExists)
	}

	// The refused admin leaves no owner behind.
	var owners int
	require.NoError(t, a.DB.Pool.QueryRow(ctx, "SELECT count(*) FROM owners").Scan(&owners))
	require.Equal(t, 1, owners)
}

func TestSessions(t *testing.T) {
	a := api.New(t)
	token := a.Login()

	var me models.Me
	a.As(token).Call(http.MethodGet, "/me", nil).Into(http.StatusOK, &me)
	require.Equal(t, "sophia", me.Handle)

	a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: api.AdminEmail, Password: "wrong"}).
		Problem(http.StatusUnauthorized, "invalid-credentials")
	a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: "x@example.com", Password: api.AdminPassword}).
		Problem(http.StatusUnauthorized, "invalid-credentials")

	var second models.Session
	a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: " Sophia@Example.com ", Password: api.AdminPassword}).
		Into(http.StatusOK, &second)

	// Only the hash is stored.
	var stored int
	require.NoError(t, a.DB.Pool.QueryRow(t.Context(),
		"SELECT count(*) FROM admin_sessions WHERE position($1::bytea in token_hash) > 0", []byte(token)).Scan(&stored))
	require.Zero(t, stored)

	// Logging out ends that session and no other.
	require.Equal(t, http.StatusNoContent, a.As(token).Call(http.MethodPost, "/admin/logout", nil).Status)
	a.As(token).Call(http.MethodGet, "/me", nil).Problem(http.StatusUnauthorized, "invalid-token")
	require.Equal(t, http.StatusOK, a.As(second.Token).Call(http.MethodGet, "/me", nil).Status)

	// An expired one stops working.
	_, err := a.DB.Pool.Exec(t.Context(), "UPDATE admin_sessions SET expires_at = now()")
	require.NoError(t, err)
	a.As(second.Token).Call(http.MethodGet, "/me", nil).Problem(http.StatusUnauthorized, "invalid-token")
}

func TestResetPasswordEndsEverySession(t *testing.T) {
	a := api.New(t)
	token := a.Login()

	require.NoError(t, a.Admins.ResetPassword(t.Context(), "another long password"))

	a.As(token).Call(http.MethodGet, "/me", nil).Problem(http.StatusUnauthorized, "invalid-token")
	a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: api.AdminEmail, Password: api.AdminPassword}).
		Problem(http.StatusUnauthorized, "invalid-credentials")
	a.Call(http.MethodPost, "/admin/login", models.LoginInput{Email: api.AdminEmail, Password: "another long password"}).
		Into(http.StatusOK, new(models.Session))
}
