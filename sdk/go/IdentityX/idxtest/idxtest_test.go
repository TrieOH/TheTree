package idxtest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/TheTree/sdk/go/IdentityX/idxtest"
)

func client(t *testing.T, config idx.Config) *idx.Client {
	t.Helper()
	c, err := idx.NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// The real client checks the signature, the issuer and the audience.
func TestATokenIsTheOneOfItsPerson(t *testing.T) {
	identityx := idxtest.New(t)
	ana := identityx.Person()
	deadline := time.Now().Add(-time.Hour)

	verify := func() *idx.Identity {
		t.Helper()
		claims, err := client(t, identityx.Config()).Tokens.VerifyAccessToken(t.Context(), ana.Token())
		if err != nil {
			t.Fatal(err)
		}
		return idx.IdentityFromClaims(claims)
	}
	got := verify()
	if got.Sub.ID != ana.ID || *got.Sub.Email != ana.Email || *got.Sub.ProjectID != identityx.ProjectID || got.Sub.VerifiedAt == nil {
		t.Errorf("the token is of %+v, want %s", got.Sub, ana.ID)
	}
	if got.LegalAcceptanceOverdue(time.Now()) {
		t.Error("she has nothing to accept")
	}
	ana.Unverify()
	ana.MustAcceptBy(deadline)
	got = verify()
	if got.Sub.VerifiedAt != nil || !got.LegalAcceptanceOverdue(time.Now()) {
		t.Errorf("a new token doesn't show what changed: %+v", got)
	}

	_, err := client(t, idxtest.New(t).Config()).Tokens.VerifyAccessToken(t.Context(), ana.Token())
	if err == nil {
		t.Error("another IdentityX took her token")
	}
}

func TestOnlyThePeopleOfTheTestExist(t *testing.T) {
	identityx := idxtest.New(t)
	c := client(t, identityx.Config())
	ana, bob := identityx.Person(), identityx.PersonAt("Bob+1@people.test")

	byID, err := c.Actors.GetByID(t.Context(), ana.ID)
	if err != nil || *byID.Email != ana.Email || byID.VerifiedAt == nil {
		t.Errorf("by ID: %+v, %v", byID, err)
	}
	byEmail, err := c.Actors.GetByEmail(t.Context(), "bob+1@people.test")
	if err != nil || byEmail.ID != bob.ID {
		t.Errorf("by address: %+v, %v", byEmail, err)
	}
	_, err = c.Actors.GetByID(t.Context(), uuid.New())
	if !idx.IsNotFound(err) {
		t.Errorf("a stranger: %v, want a 404", err)
	}
	bob.Delete()
	_, err = c.Actors.GetByEmail(t.Context(), bob.Email)
	if !idx.IsNotFound(err) {
		t.Errorf("somebody deleted: %v, want a 404", err)
	}
	some, err := c.Actors.BatchGet(t.Context(), []uuid.UUID{ana.ID, bob.ID, uuid.New()})
	if err != nil || len(some) != 1 || some[0].ID != ana.ID {
		t.Errorf("a batch: %+v, %v; want only Ana", some, err)
	}
}

func TestClosingAnAccount(t *testing.T) {
	identityx := idxtest.New(t)
	c := client(t, identityx.Config())
	ana := identityx.Person()
	err := c.Actors.Deactivate(t.Context(), ana.Token())
	if err != nil {
		t.Fatal(err)
	}
	actor, err := c.Actors.GetByID(t.Context(), ana.ID)
	if err != nil || actor.DeactivatedAt == nil || ana.ClosedAt() == nil {
		t.Errorf("it isn't closed: %+v, %v", actor, err)
	}
	ana.Reopen()
	if ana.ClosedAt() != nil {
		t.Error("it's still closed after she came back")
	}
	err = c.Actors.Deactivate(t.Context(), "not-a-token")
	if !idx.IsUnauthorized(err) {
		t.Errorf("a wrong token: %v, want a 401", err)
	}
}

func TestATestCanMakeItFail(t *testing.T) {
	identityx := idxtest.New(t)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/deactivate" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		identityx.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	config := identityx.Config()
	config.BaseURL = front.URL
	c, ana := client(t, config), identityx.Person()

	err := c.Actors.Deactivate(t.Context(), ana.Token())
	if !idx.IsConflict(err) || ana.ClosedAt() != nil {
		t.Errorf("closing: %v, want the 409 of the test", err)
	}
	_, err = c.Tokens.VerifyAccessToken(t.Context(), ana.Token())
	if err != nil {
		t.Errorf("the rest should still work: %v", err)
	}
}
