package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"IdentityX/models"
)

func serveThroughJWT(t *testing.T, jwt func(http.Handler) http.Handler, token string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var identityID string
	handler := jwt(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ident, err := models.RequireIdentity(r.Context())
		if err != nil {
			http.Error(w, "identity missing", http.StatusInternalServerError)
			return
		}
		identityID = ident.Sub.ID.String()
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec, identityID
}

func TestJWTAuth(t *testing.T) {
	s := newSession(t)
	jwt := s.auths.Primitives().JWT

	rec, identityID := serveThroughJWT(t, jwt, s.pair.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("a clean token: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	if identityID != s.actor.ID.String() {
		t.Fatalf("want identity %s, got %s", s.actor.ID, identityID)
	}
	rec, _ = serveThroughJWT(t, jwt, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: want 401, got %d %s", rec.Code, rec.Body.String())
	}
	err := s.tokens.Revoke(context.Background(), s.pair.AccessToken)
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	rec, _ = serveThroughJWT(t, jwt, s.pair.AccessToken)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a revoked token: want 401, got %d %s", rec.Code, rec.Body.String())
	}
}
