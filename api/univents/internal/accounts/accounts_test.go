package accounts_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"univents/internal/accounts"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// TestFinder_NoAccount pins that an account IdentityX doesn't know is told
// apart from a failed lookup.
func TestFinder_NoAccount(t *testing.T) {
	for status, unknown := range map[int]bool{http.StatusNotFound: true, http.StatusForbidden: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		t.Cleanup(srv.Close)
		client, err := idx.NewClient(idx.Config{BaseURL: srv.URL, APIKey: "test", ProjectID: uuid.New()})
		if err != nil {
			t.Fatalf("idx client: %v", err)
		}
		finder := accounts.New(client.Actors)

		_, byEmail := finder.GetByEmail(context.Background(), "someone@example.com")
		_, byID := finder.GetByID(context.Background(), uuid.New())
		for _, err := range []error{byEmail, byID} {
			if err == nil || errors.Is(err, accounts.ErrNotFound) != unknown {
				t.Errorf("answer %d: err = %v, want ErrNotFound: %v", status, err, unknown)
			}
		}
	}
}
