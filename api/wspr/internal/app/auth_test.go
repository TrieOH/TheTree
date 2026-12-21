package app

import (
	"net/http"
	"testing"

	"wspr/internal/problems"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoCredentialIsAcceptedYet(t *testing.T) {
	auth := authenticators()

	_, err := auth.JWT(t.Context(), "anything")
	require.Error(t, err)
	problem := problems.Mapper(nil)(err)
	assert.Equal(t, http.StatusUnauthorized, problem.Status)
	assert.Equal(t, "invalid-token", problem.Type)

	_, err = auth.APIKey(t.Context(), "anything")
	require.Error(t, err)
	problem = problems.Mapper(nil)(err)
	assert.Equal(t, http.StatusUnauthorized, problem.Status)
	assert.Equal(t, "invalid-api-key", problem.Type)
}
