package authn_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

func deactivate(who *api.Person, projects ...string) apitest.Answer {
	return who.Call(http.MethodPost, "/auth/deactivate", api.Object{"confirm_project_names": projects})
}

func profile(who *api.Person, handle string) {
	who.Call(http.MethodPut, "/actors/"+who.ID.String()+"/profile", api.Object{"handle": handle, "visibility": "public", "profile": api.Object{}}).Is(http.StatusOK)
}

func TestDeactivatingConfirmsTheProjects(t *testing.T) {
	f := api.New(t)
	ana := f.Person("ana@example.com")
	org := f.Org(ana, "acme")
	deactivate(ana).Problem(http.StatusConflict, "actor-owns-active-organizations")
	ana.Call(http.MethodDelete, api.OrgPath(org, ""), nil).Is(http.StatusNoContent)

	f.Project(ana, nil, "alpha")
	f.Project(ana, nil, "beta")
	for name, projects := range map[string][]string{
		"none": nil, "one is missing": {"alpha"}, "another case": {"Alpha", "beta"}, "one too many": {"alpha", "beta", "gamma"},
	} {
		t.Log(name)
		deactivate(ana, projects...).Problem(http.StatusBadRequest, "project-names-confirmation-mismatch")
	}
	if n := f.Database.Count(t, `projects WHERE owner_id = $1 AND deactivated_at IS NULL`, ana.ID); n != 2 {
		t.Errorf("being refused left %d projects active, want both", n)
	}
	deactivate(ana, " beta ", "alpha").Is(http.StatusNoContent)
	if n := f.Database.Count(t, `projects WHERE owner_id = $1 AND deactivated_at IS NULL`, ana.ID); n != 0 {
		t.Errorf("%d projects are still active", n)
	}
	ana.Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "token-revoked")
}

// Whoever deactivates disappears with what is theirs, and has 30 days to sign
// in and get it all back.
func TestComingBackAfterDeactivating(t *testing.T) {
	f := api.New(t)
	ana, someone := f.Account("ana@example.com", nil), f.Person("someone@example.com")
	org := f.Org(ana, "ana-org")
	ana.Call(http.MethodDelete, api.OrgPath(org, ""), nil).Is(http.StatusNoContent)
	project := f.Project(ana, nil, "anaapp")
	profile(ana, "ana-lgpd")
	shown := func(want int) {
		t.Helper()
		someone.Call(http.MethodGet, "/profiles/by-handle/ana-lgpd", nil).Is(want)
		someone.Call(http.MethodGet, "/actors/"+ana.ID.String()+"/profile", nil).Is(want)
		f.Call(http.MethodGet, "/directory/projects/"+project.ID.String(), nil).Is(want)
	}

	shown(http.StatusOK)
	deactivate(ana, "anaapp").Is(http.StatusNoContent)
	shown(http.StatusNotFound)
	api.NextSecond()
	back := f.As(api.DecodeTokens(t, f.Login(t, "ana@example.com", api.Password, nil), http.StatusOK).AccessToken)
	shown(http.StatusOK)
	back.Call(http.MethodGet, api.ProjectPath(project, ""), nil).Is(http.StatusOK)

	back.Call(http.MethodPost, "/auth/deactivate", api.Object{"confirm_project_names": []string{"anaapp"}}).Is(http.StatusNoContent)
	f.Exec(`UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, ana.ID)
	api.WantProblem(t, f.Login(t, "ana@example.com", api.Password, nil), http.StatusUnauthorized, "invalid-credentials")
	shown(http.StatusNotFound)

	// The day after they're deleted, unlike who still has time.
	bia := f.Person("bia@example.com")
	deactivate(bia).Is(http.StatusNoContent)
	f.Exec(`UPDATE actors SET deactivated_at = NOW() - INTERVAL '10 days' WHERE id = $1`, bia.ID)
	f.RunJob(t, "purge_deactivated_actors")
	for what, from := range map[string]string{
		"her account": `actors WHERE id = '` + ana.ID.String() + `'`, "her project": `projects WHERE id = '` + project.ID.String() + `'`,
		"her name on the organization she had": `organizations WHERE owner_id = '` + ana.ID.String() + `'`,
	} {
		if n := f.Database.Count(t, from); n != 0 {
			t.Errorf("%s is still there", what)
		}
	}
	if n := f.Database.Count(t, `actors WHERE id = $1`, bia.ID); n != 1 {
		t.Error("bia still had 20 days")
	}
	profile(someone, "ana-lgpd") // the handle is free
}

// A project's own user has nothing on the platform to confirm.
func TestDeactivatingAProjectsUser(t *testing.T) {
	f := api.New(t)
	ana := f.User(f.App.ID, "ana@example.com")
	path := f.Path("/actors/" + ana.ID.String() + "/profile")
	ana.Call(http.MethodPut, path, api.Object{"handle": "ana", "visibility": "public", "profile": api.Object{}}).Is(http.StatusOK)
	bia := f.User(f.App.ID, "bia@example.com")
	bia.Call(http.MethodGet, path, nil).Is(http.StatusOK)

	ana.Call(http.MethodPost, "/auth/deactivate", api.Object{}).Is(http.StatusNoContent)
	ana.Call(http.MethodGet, "/auth/introspect", nil).Problem(http.StatusUnauthorized, "token-revoked")
	bia.Call(http.MethodGet, path, nil).Problem(http.StatusNotFound, "not-found")
}

func TestExportingAnAccount(t *testing.T) {
	f := api.New(t)
	ana := f.Account("ana@example.com", nil)
	profile(ana, "ana-export")
	org, project := f.Org(ana, "export-org"), f.Project(ana, nil, "exportproj")
	f.Provider.As("ana-google", "ana@example.com")
	if rec := f.LinkCallback(t, "google", ana.Token, f.LinkState(t, ana.Token)); rec.Code != http.StatusCreated {
		t.Fatalf("link google: %d %s", rec.Code, rec.Body)
	}
	owner := f.Person("owner@example.com")
	owner.Call(http.MethodPost, api.OrgPath(f.Org(owner, "inviting"), "/invitations"), api.Object{"email": "ana@example.com", "role": "member"}).Is(http.StatusCreated)

	answer := ana.Call(http.MethodGet, "/me/export", nil)
	got := answer.Read[models.AccountDataExport](http.StatusOK)
	if got.Actor.ID != ana.ID || got.Profile == nil || *got.Profile.Handle != "ana-export" ||
		len(got.ExternalIdentities) != 1 || got.ExternalIdentities[0].Provider != models.GoogleIdentityProvider ||
		len(got.Organizations) != 1 || got.Organizations[0].OrganizationID != org.ID ||
		len(got.Projects) != 1 || got.Projects[0].ProjectID != project.ID ||
		len(got.Notifications) != 1 || got.Notifications[0].Kind != models.InvitationTargetKindOrganization.NotificationKind() {
		t.Errorf("exported %s", answer.Body)
	}
	secrets := f.Database.All[string](t, `SELECT encrypted_access_token FROM actor_external_identities UNION ALL SELECT password_hash FROM actors WHERE id = $1`, ana.ID)
	for _, secret := range append(secrets, "password_hash", "encrypted_access_token", "encrypted_refresh_token") {
		if strings.Contains(string(answer.Body), secret) {
			t.Errorf("the export has %q", secret)
		}
	}
}

func TestExportingAProjectsUser(t *testing.T) {
	f := api.New(t)
	_, err := f.DB.InsertLegalDocument(t.Context(), db.InsertLegalDocumentParams{
		ProjectID: &f.App.ID, Kind: models.LegalTerms, Major: 1, Change: models.LegalMajor,
		Summary: "First version.", Content: "Terms", ContentHash: "abc", EffectiveAt: time.Now(),
	})
	api.Must(t, "publish", err)
	rec := f.Do(t, http.MethodPost, "/auth/register"+api.ScopeQuery(&f.App.ID), "",
		api.SignUpBody("ana@example.com", `[{"document":"terms","version":"1.0","accepted":true}]`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("sign up: %d %s", rec.Code, rec.Body)
	}
	ana := f.As(api.DecodeTokens(t, f.Login(t, "ana@example.com", api.Password, &f.App.ID), http.StatusOK).AccessToken)

	got := ana.Call(http.MethodGet, "/me/export", nil).Read[models.AccountDataExport](http.StatusOK)
	if got.Actor.ProjectID == nil || *got.Actor.ProjectID != f.App.ID || len(got.Organizations)+len(got.Projects) != 0 || len(got.LegalAcceptances) != 1 {
		t.Fatalf("exported %+v", got)
	}
	accepted := got.LegalAcceptances[0]
	if accepted.Kind != models.LegalTerms || accepted.Version.String() != "1.0" || accepted.ContentHash != "abc" ||
		accepted.Source != models.LegalAcceptedAtSignUp || accepted.AcceptedAt.IsZero() {
		t.Errorf("it must say which version, its hash, how and when: %+v", accepted)
	}
	f.WithKey(f.APIKey(t, f.AppOwner().Token, f.App.ID)).Call(http.MethodGet, "/me/export", nil).Is(http.StatusUnauthorized)
}
