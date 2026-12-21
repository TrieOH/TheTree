package admin

import (
	"errors"
	"strings"
	"testing"

	"wspr/errs"
	"wspr/models"
	"wspr/ports"

	"github.com/ovechkin-dm/mockio/v2/mock"
	"github.com/stretchr/testify/require"
)

func TestADatabaseErrorIsNotAWrongPassword(t *testing.T) {
	ctrl := mock.NewMockController(t)
	repo := mock.Mock[ports.AdminRepo](ctrl)
	down := errors.New("database down")
	_ = mock.When(repo.Get(mock.AnyContext())).ThenReturn(nil, down)

	_, err := New(Deps{Admin: repo}).Login(t.Context(), models.LoginInput{Email: "a@b", Password: "x"})
	require.ErrorIs(t, err, down)
	require.NotErrorIs(t, err, errs.ErrInvalidCredentials)
}

func TestAuthenticateSkipsTheDatabaseForForeignTokens(t *testing.T) {
	ctrl := mock.NewMockController(t)
	repo := mock.Mock[ports.AdminRepo](ctrl)

	_, err := New(Deps{Admin: repo}).Authenticate(t.Context(), "eyJhbGciOi.jwt.token")
	require.ErrorIs(t, err, errs.ErrInvalidToken)
	_, _ = mock.Verify(repo, mock.Never()).GetBySession(mock.AnyContext(), mock.Any[[]byte]())
}

func TestTokensAreRandomAndPrefixed(t *testing.T) {
	a, b := newToken(), newToken()
	require.NotEqual(t, a, b)
	require.True(t, strings.HasPrefix(a, tokenPrefix))
	require.Len(t, a, len(tokenPrefix)+43)
}
