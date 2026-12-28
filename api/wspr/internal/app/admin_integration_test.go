package app

import (
	"net/http"
	"testing"

	"wspr/gen/errs"
	"wspr/models"

	"github.com/stretchr/testify/require"
)

func TestThereIsOnlyOneAdmin(t *testing.T) {
	a := newAPI(t)
	ctx := t.Context()

	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: adminEmail, Password: adminPassword}).
		problem(http.StatusUnauthorized, "invalid-credentials")
	require.ErrorIs(t, a.admins.ResetPassword(ctx, adminPassword), errs.ErrNoAdmin)

	_, err := a.admins.Create(ctx, "admin", adminEmail, adminPassword)
	require.ErrorIs(t, err, errs.ErrHandleReserved)
	_, err = a.admins.Create(ctx, "sophia", "no-at-sign", adminPassword)
	require.ErrorIs(t, err, errs.ErrInvalidEmail)
	_, err = a.admins.Create(ctx, "sophia", adminEmail, "short")
	require.ErrorIs(t, err, errs.ErrPasswordTooShort)

	_, err = a.admins.Create(ctx, "sophia", adminEmail, adminPassword)
	require.NoError(t, err)
	for _, handle := range []string{"second", "sophia"} {
		_, err = a.admins.Create(ctx, handle, "second@example.com", adminPassword)
		require.ErrorIs(t, err, errs.ErrAdminExists)
	}

	// The refused admin leaves no owner behind.
	var owners int
	require.NoError(t, a.pool.QueryRow(ctx, "SELECT count(*) FROM owners").Scan(&owners))
	require.Equal(t, 1, owners)
}

func TestSessions(t *testing.T) {
	a := newAPI(t)
	token := a.login()

	var me models.Me
	a.call(token, http.MethodGet, "/me", nil).into(http.StatusOK, &me)
	require.Equal(t, "sophia", me.Handle)

	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: adminEmail, Password: "wrong"}).
		problem(http.StatusUnauthorized, "invalid-credentials")
	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: "x@example.com", Password: adminPassword}).
		problem(http.StatusUnauthorized, "invalid-credentials")

	var second models.Session
	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: " Sophia@Example.com ", Password: adminPassword}).
		into(http.StatusOK, &second)

	// Only the hash is stored.
	var stored int
	require.NoError(t, a.pool.QueryRow(t.Context(),
		"SELECT count(*) FROM admin_sessions WHERE position($1::bytea in token_hash) > 0", []byte(token)).Scan(&stored))
	require.Zero(t, stored)

	// Logging out ends that session and no other.
	require.Equal(t, http.StatusNoContent, a.call(token, http.MethodPost, "/admin/logout", nil).Status)
	a.call(token, http.MethodGet, "/me", nil).problem(http.StatusUnauthorized, "invalid-token")
	require.Equal(t, http.StatusOK, a.call(second.Token, http.MethodGet, "/me", nil).Status)

	// An expired one stops working.
	_, err := a.pool.Exec(t.Context(), "UPDATE admin_sessions SET expires_at = now()")
	require.NoError(t, err)
	a.call(second.Token, http.MethodGet, "/me", nil).problem(http.StatusUnauthorized, "invalid-token")
}

func TestResetPasswordEndsEverySession(t *testing.T) {
	a := newAPI(t)
	token := a.login()

	require.NoError(t, a.admins.ResetPassword(t.Context(), "another long password"))

	a.call(token, http.MethodGet, "/me", nil).problem(http.StatusUnauthorized, "invalid-token")
	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: adminEmail, Password: adminPassword}).
		problem(http.StatusUnauthorized, "invalid-credentials")
	a.call("", http.MethodPost, "/admin/login", models.LoginInput{Email: adminEmail, Password: "another long password"}).
		into(http.StatusOK, new(models.Session))
}
