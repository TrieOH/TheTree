package api_keys_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/apikeys"
	"lib/testing/pgtest"
)

// The routes let a project's service in, and take a user's key only where a
// user may do something with it. The rules themselves are the oracle's.
func TestAPIKeyRoutesRealDB(t *testing.T) {
	f := api.New(t)
	owner, ownerToken := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	f.Register(t, "maria@example.com", api.Password, &f.App.ID)
	maria := f.ActorByEmail(t, "maria@example.com", &f.App.ID)
	project := "/projects/" + f.App.ID.String()
	server := f.APIKey(t, ownerToken, f.App.ID)
	with := func(key, method, path, body string, status int, want string) {
		t.Helper()
		api.WantProblem(t, f.Do(t, method, path, "", body, "X-API-KEY", key), status, want)
	}

	made := api.DecodeAs[models.CreateAPIKeyResponse](t, f.Do(t, http.MethodPost, project+"/api_keys", "",
		`{"subject_id":"`+maria.ID.String()+`","name":"script","env":"live"}`, "X-API-KEY", server), http.StatusCreated)
	hers := made.RawKey
	with(server, http.MethodGet, project+"/api_keys?subject_id="+maria.ID.String(), "", http.StatusOK, made.Key.ID.String())
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusOK, maria.ID.String())
	for path, method := range map[string]string{
		"/me/export":            http.MethodGet,
		"/me/notifications":     http.MethodGet,
		"/auth/identities":      http.MethodGet,
		"/auth/change-password": http.MethodPost,
		"/auth/change-email":    http.MethodPost,
		"/auth/deactivate":      http.MethodPost,
		"/auth/logout-all":      http.MethodPost,
	} {
		with(hers, method, path, `{}`, http.StatusUnauthorized, "")
	}
	with(hers, http.MethodGet, project+"/actors", "", http.StatusForbidden, "insufficient-role")
	with(hers, http.MethodGet, project+"/api_keys", "", http.StatusForbidden, "insufficient-role")

	with(server, http.MethodPost, f.UserBan(maria.ID), api.BanBody, http.StatusCreated, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusUnauthorized, "invalid-api-key")
	with(server, http.MethodDelete, f.UserBan(maria.ID), "", http.StatusNoContent, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusOK, "")

	// The service's key leaked.
	keyID := f.Scalar(t, `SELECT created_with::text FROM api_keys WHERE id = $1`, made.Key.ID)
	f.Want(t, http.MethodDelete, project+"/api_keys/"+keyID+"?revoke_made=true", ownerToken, "", http.StatusNoContent, "")
	with(hers, http.MethodGet, "/auth/introspect", "", http.StatusUnauthorized, "invalid-api-key")
}

// A key acts as its subject. Only an admin makes one, and only for the
// project's own services.
func TestMakingAnAPIKey(t *testing.T) {
	f := api.New(t)
	owner, admin, member, stranger := f.AppOwner(), f.Person("admin@example.com"), f.Person("member@example.com"), f.Person("stranger@example.com")
	f.Join(f.Path(""), owner, admin, models.InvitationRoleAdmin)
	f.Join(f.Path(""), owner, member, models.InvitationRoleMember)
	service := f.Service(t, f.App.ID)
	key := func(subject *models.Actor) api.Object {
		return api.Object{"subject_id": subject.ID, "name": "server", "env": "live"}
	}

	for _, who := range []*api.Person{member, stranger} {
		who.Call(http.MethodPost, f.Path("/api_keys"), key(service)).Problem(http.StatusForbidden, "insufficient-role")
	}
	made := admin.Call(http.MethodPost, f.Path("/api_keys"), key(service)).Read[models.CreateAPIKeyResponse](http.StatusCreated)
	if made.RawKey == "" || made.Key.SubjectID != service.ID {
		t.Errorf("made = %+v", made.Key)
	}
	byHand := f.Database.Count(t, `api_keys WHERE id = $1 AND created_by = $2 AND created_with IS NULL`, made.Key.ID, admin.ID)
	if byHand != 1 {
		t.Error("the key doesn't say that the admin made it in person")
	}

	other := f.Project(admin, nil, "other")
	for _, subject := range []*models.Actor{admin.Actor, stranger.Actor, f.Service(t, other.ID)} { // none of them the project's
		admin.Call(http.MethodPost, f.Path("/api_keys"), key(subject)).Problem(http.StatusNotFound, "not-found")
	}
	admin.Call(http.MethodPost, f.Path("/api_keys"), key(f.User(f.App.ID, "ana@example.com").Actor)).Problem(http.StatusForbidden, "insufficient-role")
}

// The limits per address believe what a project's server says of its users'.
func TestWhichProjectAKeyIsAServerOf(t *testing.T) {
	f := api.New(t)
	owner, ana := f.AppOwner(), f.User(f.App.ID, "ana@example.com")
	other := f.Project(owner, nil, "other")
	server := func() string { return f.APIKey(t, owner.Token, f.App.ID) }
	edited := func(sql string, args ...any) string {
		key := server()
		parsed, err := apikeys.ParseAPIKey(key)
		api.Must(t, "parse the key", err)
		f.Exec(`UPDATE api_keys SET `+sql+` WHERE display_prefix = '`+parsed.DisplayPrefix+`'`, args...)
		return key
	}
	hers := f.WithKey(server()).Call(http.MethodPost, f.Path("/api_keys"), api.Object{"subject_id": ana.ID, "name": "script", "env": "live"}).
		Read[models.CreateAPIKeyResponse](http.StatusCreated).RawKey

	for name, tc := range map[string]struct{ key, want string }{
		"a server's":                           {server(), f.App.ID.String()},
		"a user's":                             {hers, ""},
		"expired":                              {edited(`expires_at = $1`, time.Now().Add(-time.Hour)), ""},
		"of another project's than its server": {edited(`project_id = $1`, other.ID), ""},
		"not a key":                            {"nope", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := f.APIKeys.KeyProject(t.Context(), tc.key)
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("got %q, %v, want %q", got, ok, tc.want)
			}
		})
	}
}

// A database that is down doesn't make a key invalid.
func TestAuthenticatingWithTheDatabaseDown(t *testing.T) {
	down := errors.New("the database is down")
	generated, err := apikeys.GenerateAPIKey("acme", "prod", []byte("secret"))
	api.Must(t, "generate a key", err)

	_, err = api_keys.New(api_keys.Deps{DB: db.NewDB(pgtest.Broken(t, down)), HmacSecret: []byte("secret")}).Authenticate(t.Context(), generated.Raw)
	if !errors.Is(err, down) || errors.Is(err, errs.ErrInvalidAPIKey) {
		t.Fatalf("got %v, want the database's error", err)
	}
}
