package app_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// What people send is cleaned and checked by its type, in every route.
func TestValuesOverHTTP(t *testing.T) {
	f := api.New(t)

	f.Register(t, "  Sophia@Example.COM ", api.Password, nil)
	owner := f.ActorByEmail(t, "sophia@example.com", nil)
	api.DecodeTokens(t, f.Login(t, "SOPHIA@example.com\\n", api.Password, nil), http.StatusOK)
	_, token := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	if owner.Email == nil || *owner.Email != "sophia@example.com" {
		t.Fatalf("stored as %v", owner.Email)
	}

	for _, c := range []struct{ path, body, field string }{
		{"/auth/register", `{"email":"nope","password":"` + api.Password + `"}`, "email"},
		{"/auth/register", `{"email":"a@example.com","password":"short"}`, "password"},
		{"/auth/forgot-password", `{"email":"a@b@example.com"}`, "email"},
		{"/organizations", `{"name":"Org","slug":"admin"}`, "slug"},
		{"/organizations", `{"name":"Org","slug":"My Org"}`, "slug"},
		{"/organizations", `{"name":"Org","slug":"org","pfp_url":"javascript:alert(1)"}`, "pfp_url"},
		{"/projects", `{"name":"Project","brand_slug":"Pay-1"}`, "brand_slug"},
		{"/projects", `{"name":"Project","brand_slug":"pay","logo_url":"../logo.png"}`, "logo_url"},
	} {
		f.Want(t, http.MethodPost, c.path, token, c.body, http.StatusBadRequest, `"field":"`+c.field+`"`)
	}

	f.Want(t, http.MethodPost, "/organizations", token,
		`{"name":"Org","slug":"trieoh-labs","pfp_url":"profiles/images/0195f3a1-sophie.png"}`, http.StatusCreated, `"slug":"trieoh-labs"`)
}
