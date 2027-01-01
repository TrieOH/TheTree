package projects_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
)

func directory(t *testing.T, f *api.API, query string) models.ListedProjectList {
	t.Helper()
	return api.DecodeAs[models.ListedProjectList](t, f.Do(t, http.MethodGet, "/directory/projects"+query, "", ""), http.StatusOK)
}

func names(list models.ListedProjectList) string {
	out := make([]string, len(list.Items))
	for i, p := range list.Items {
		out[i] = p.Name
	}
	return strings.Join(out, ",")
}

// wantSearches checks that the search only finds what is shown, and takes no
// pattern.
func wantSearches(t *testing.T, f *api.API, searches map[string]string) {
	t.Helper()
	for q, want := range searches {
		if got := names(directory(t, f, "?q="+q)); got != want {
			t.Errorf("q=%s finds %q, want %q", q, got, want)
		}
	}
	api.WantProblem(t, f.Do(t, http.MethodGet, "/directory/projects?q="+strings.Repeat("a", 101), "", ""), http.StatusBadRequest, "at most 100")
}

// wantPages checks that paging walks through all of it once.
func wantPages(t *testing.T, f *api.API, all string) {
	t.Helper()
	var walked []string
	next := ""
	for range 5 {
		page := directory(t, f, "?limit=2"+next)
		walked = append(walked, names(page))
		if page.NextCursor == nil {
			break
		}
		next = "&cursor=" + page.NextCursor.String()
	}
	if got := strings.Join(walked, "|"); got != "Delta,Gamma|Beta,Alpha" {
		t.Errorf("pages: %s", got)
	}
	if got := names(directory(t, f, "?limit=1000")); got != all {
		t.Errorf("a limit out of range is brought into it: %s", got)
	}
	api.WantProblem(t, f.Do(t, http.MethodGet, "/directory/projects?q="+strings.Repeat("a", 101), "", ""), http.StatusBadRequest, "at most 100")
}

func TestDirectory(t *testing.T) {
	f := api.New(t)
	owner, token := f.SignUp(t, "maker@example.com")
	f.Exec(`UPDATE projects SET deleted_at = NOW() WHERE id = $1`, f.App.ID)
	secretOrg, err := f.DB.CreateOrganization(t.Context(), db.CreateOrganizationParams{
		OwnerID: &owner.ID, Name: "Hushhush", Slug: "hushhush", Visibility: models.ProfileVisibilityPrivate,
	})
	api.Must(t, "org", err)
	add := func(name, more string) uuid.UUID {
		t.Helper()
		id := uuid.NewV7()
		f.Exec(`INSERT INTO projects (id, owner_id, brand_slug, name) VALUES ($1, $2, 'zzslug', $3)`, id, owner.ID, name)
		if more != "" {
			f.Exec(`UPDATE projects SET `+more+` WHERE id = $1`, id)
		}
		return id
	}
	first := add("Alpha", `description = '100% cotton', support_email = 'zzsupport@example.com', logo_url = 'https://logo.test/a.png'`)
	add("Beta", `domain = 'zzpending.example.com', domain_token = 'zztoken'`)
	add("Gamma", `domain = 'gamma.example.com', domain_token = 'zztoken', domain_verified_at = NOW()`)
	inOrg := add("Delta", `organization_id = '`+secretOrg.ID.String()+`'`)
	gone := add("Deleted", `deleted_at = NOW()`)
	paused := add("Paused", `deactivated_at = NOW()`)
	f.Exec(`INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id) VALUES ($1, 'zzlegal', 'cpf', 'x')`, first)

	all := directory(t, f, "")
	if names(all) != "Delta,Gamma,Beta,Alpha" || all.NextCursor != nil {
		t.Fatalf("directory: %s, next %v", names(all), all.NextCursor)
	}

	// Exactly the public fields, and nothing of an unverified domain.
	raw := api.DecodeAs[struct {
		Items []map[string]any `json:"items"`
	}](t, f.Do(t, http.MethodGet, "/directory/projects", "", ""), http.StatusOK)
	for _, item := range raw.Items {
		if len(item) != 6 {
			t.Errorf("listed with other fields: %v", item)
		}
		for _, field := range []string{"id", "name", "description", "logo_url", "domain", "verified"} {
			if _, ok := item[field]; !ok {
				t.Errorf("%s is missing in %v", field, item)
			}
		}
		if item["verified"] != false || (item["domain"] != nil) != (item["name"] == "Gamma") {
			t.Errorf("verified or domain: %v", item)
		}
	}

	wantSearches(t, f, map[string]string{
		"ALPH": "Alpha", "cotton": "Alpha", "gamma.example": "Gamma", "%25": "Alpha", "_": "", "%5C": "",
		"zzpending": "", "zzslug": "", "zzsupport": "", "zztoken": "", "zzlegal": "", "maker": "", "hush": "",
		owner.ID.String(): "", secretOrg.ID.String(): "", "Deleted": "", "Paused": "", "Al%00pha%ff": "Alpha",
	})
	wantPages(t, f, names(all))

	// Its page. What isn't listed answers as what never was.
	page := func(id uuid.UUID) *httptest.ResponseRecorder {
		return f.Do(t, http.MethodGet, "/directory/projects/"+id.String(), token, "")
	}
	api.WantProblem(t, page(first), http.StatusOK, `"terms_path":null`)
	api.WantProblem(t, page(inOrg), http.StatusOK, `"name":"Delta"`)
	if body := page(inOrg).Body.String(); strings.Contains(body, secretOrg.ID.String()) || strings.Contains(body, owner.ID.String()) {
		t.Errorf("the page tells whose it is: %s", body)
	}
	_, err = f.DB.InsertLegalDocument(t.Context(), db.InsertLegalDocumentParams{
		ProjectID: &first, Kind: models.LegalTerms, Major: 1, Change: models.LegalMajor,
		Summary: "Changed.", Content: "Text", ContentHash: "hash", EffectiveAt: time.Now().Add(time.Hour),
	})
	api.Must(t, "publish", err)
	api.WantProblem(t, page(first), http.StatusOK, `"terms_path":"/projects/`+first.String()+`/legal-documents/terms"`)
	unknown := uuid.New()
	want := strings.ReplaceAll(page(unknown).Body.String(), unknown.String(), "ID")
	for _, id := range []uuid.UUID{gone, paused} {
		rec := page(id)
		if rec.Code != http.StatusNotFound || strings.ReplaceAll(rec.Body.String(), id.String(), "ID") != want {
			t.Errorf("tells itself apart from an unknown project: %d %s", rec.Code, rec.Body.String())
		}
	}
}
