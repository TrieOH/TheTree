package admin

import (
	"errors"
	"strings"
	"testing"

	"wspr/errs"
	"wspr/internal/sqlc"
	"wspr/models"

	"github.com/TrieOH/ts/kit/testdb"
	"github.com/stretchr/testify/require"
)

func TestADatabaseErrorIsNotAWrongPassword(t *testing.T) {
	down := errors.New("database down")
	_, err := New(Deps{DB: sqlc.NewDB(testdb.Broken(t, down))}).Login(t.Context(), models.LoginInput{Email: "a@b", Password: "x"})
	require.ErrorIs(t, err, down)
	require.NotErrorIs(t, err, errs.ErrInvalidCredentials)
}

func TestAuthenticateSkipsTheDatabaseForForeignTokens(t *testing.T) {
	// Reaching the database would fail with another error.
	_, err := New(Deps{DB: sqlc.NewDB(testdb.Broken(t, errors.New("asked the database")))}).Authenticate(t.Context(), "eyJhbGciOi.jwt.token")
	require.ErrorIs(t, err, errs.ErrInvalidToken)
}

func TestTokensAreRandomAndPrefixed(t *testing.T) {
	a, b := newToken(), newToken()
	require.NotEqual(t, a, b)
	require.True(t, strings.HasPrefix(a, tokenPrefix))
	require.Len(t, a, len(tokenPrefix)+43)
}
