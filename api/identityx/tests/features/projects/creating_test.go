package projects_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

// The made-up ids that the documentation of CPF and CNPJ uses.
const (
	exampleCPF  = "111.444.777-35"
	exampleCNPJ = "12.ABC.345/01DE-35"
)

// With the switch off, what today's fronts send still creates a project, and
// what they don't send yet is checked and kept when it comes.
func TestCreateProjectSwitchOff(t *testing.T) {
	f := api.New(t)
	owner, token := f.SignUp(t, "maker@example.com")
	api.WantProblem(t, f.CreateProject(t, token, "nothingnew", ""), http.StatusCreated, `"description":""`)

	doc := f.PublishAgreement(t, 1, time.Now().Add(30*24*time.Hour))
	bare := api.DecodeAs[models.Project](t, f.CreateProject(t, token, "stillfine", ""), http.StatusCreated)
	kind := new(models.NotificationLegalPublished)
	told, err := f.DB.ListNotificationsForActor(t.Context(), db.ListNotificationsForActorParams{ActorID: owner.ID, UnreadOnly: false, Kind: kind, Lim: 10, Off: 0})
	api.Must(t, "notifications", err)
	if len(told) != 1 || *told[0].ReferenceID != doc.ID {
		t.Errorf("an owner who missed the announcement has to hear of the agreement: %+v", told)
	}

	for name, c := range map[string]struct{ more, want string }{
		"tax id with wrong digits": {`,"legal_name":"Ana","tax_id":"111.444.777-36"`, "must be a valid CPF or CNPJ"},
		"tax id without a name":    {`,"tax_id":"` + exampleCPF + `"`, "go together"},
		"name without a tax id":    {`,"legal_name":"Ana"`, "go together"},
		"support email isn't one":  {`,"support_email":"Help <help@example.com>"`, "support_email"},
		"long description":         {`,"description":"` + strings.Repeat("é", 501) + `"`, "500"},
		"version never published":  {`,"agreement_version":"7.0"`, "never published"},
		"version that isn't one":   {`,"agreement_version":"one"`, "major.revision"},
		"language it doesn't have": {`,"agreement_version":"1.0","agreement_language":"en"`, "no text in that language"},
		"unknown language":         {`,"agreement_version":"1.0","agreement_language":"fr"`, "no text in that language"},
	} {
		rec := f.CreateProject(t, token, "badproject", c.more)
		if rec.Code/100 != 4 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}

	full := `,"description":" What it does. ","support_email":"help@example.com","legal_name":"Ana Example","tax_id":"` + exampleCPF + `","agreement_version":"1.0"`
	rec := f.CreateProject(t, token, "fullproject", full)
	created := api.DecodeAs[models.Project](t, rec, http.StatusCreated)
	if created.Description != "What it does." || created.SupportEmail == nil || *created.SupportEmail != "help@example.com" || created.ShowOnProfile {
		t.Errorf("created: %+v", created)
	}
	if body := rec.Body.String(); strings.Contains(body, "Ana Example") || strings.Contains(body, "77-35") {
		t.Errorf("the project tells who answers for it: %s", body)
	}
	if n := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1 AND document_id = $2 AND source = $3`, owner.ID, doc.ID, models.LegalAcceptedAtProjectCreation); n != 1 {
		t.Errorf("%d acceptances of the agreement, want 1", n)
	}
	api.WantProblem(t, f.Do(t, http.MethodGet, "/projects/"+bare.ID.String()+"/agreement", token, ""), http.StatusOK, `"state":"accepted"`)
}

func TestCreateProjectSwitchOn(t *testing.T) {
	f := api.New(t)
	owner, token := f.SignUp(t, "maker@example.com")
	f.RequireLegal()
	details := `,"support_email":"help@example.com","legal_name":"Ana","tax_id":"` + exampleCPF + `"`

	api.WantProblem(t, f.CreateProject(t, token, "missing", ""), http.StatusBadRequest, `"fields":["support_email","legal_name","tax_id"]`)
	api.WantProblem(t, f.CreateProject(t, token, "missing", `,"support_email":"help@example.com"`), http.StatusBadRequest, `"fields":["legal_name","tax_id"]`)
	// Nothing to accept while the agreement is a draft.
	api.WantProblem(t, f.CreateProject(t, token, "before", details), http.StatusCreated, `"name":"Acme"`)

	f.PublishAgreement(t, 1, time.Now().Add(time.Hour))
	f.PublishAgreement(t, 2, time.Now().Add(2*time.Hour))
	api.WantProblem(t, f.CreateProject(t, token, "unticked", details), http.StatusBadRequest, `"documents":["project_agreement"]`)
	api.WantProblem(t, f.CreateProject(t, token, "outdated", details+`,"agreement_version":"1.0"`), http.StatusConflict, `"current_version":"2.0"`)
	if f.Database.Count(t, `legal_acceptances WHERE actor_id = $1`, owner.ID) != 0 {
		t.Error("a refused project leaves no acceptance")
	}
	api.WantProblem(t, f.CreateProject(t, token, "ticked", details+`,"agreement_version":"2.0"`), http.StatusCreated, `"name":"Acme"`)
	// Accepting covers every project of the owner until the next major.
	api.WantProblem(t, f.CreateProject(t, token, "second", details), http.StatusCreated, `"name":"Acme"`)

	// An organization's project is its owner's to answer for.
	_, bossToken := f.SignUp(t, "boss@example.com")
	org := f.As(bossToken).Call(http.MethodPost, "/organizations", api.Object{"name": "bossorg", "slug": "bossorg"}).Read[models.Organization](http.StatusCreated)
	api.Must(t, "admin", f.DB.AddOrganizationMember(t.Context(), db.AddOrganizationMemberParams{OrganizationID: org.ID, ActorID: owner.ID, Role: models.OrganizationRoleAdmin}))
	inOrg := details + `,"organization_id":"` + org.ID.String() + `"`
	api.WantProblem(t, f.CreateProject(t, token, "orgproject", inOrg+`,"agreement_version":"2.0"`), http.StatusConflict, "owner-agreement-required")
	rec := f.Do(t, http.MethodPost, "/legal-documents/project_agreement/acceptances", bossToken, `{"version":"2.0"}`)
	api.WantProblem(t, rec, http.StatusOK, `"kind":"project_agreement"`)
	api.WantProblem(t, f.CreateProject(t, token, "orgproject", inOrg), http.StatusCreated, `"name":"Acme"`)
}
