package profiles_test

import (
	"net/http"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

// People and organizations take their handles from the same names.
func TestAPersonAndAnOrganizationCantShareAHandle(t *testing.T) {
	f := api.New(t)
	ana := f.Person("ana@example.com")
	f.Org(ana, "acme")
	save(ana, platformProfile(ana), api.Object{"handle": "acme"}).Problem(http.StatusConflict, "handle-taken")
	save(ana, platformProfile(ana), api.Object{"handle": "jane"}).Is(http.StatusOK)
	ana.Call(http.MethodPost, "/organizations", api.Object{"name": "Jane", "slug": "jane"}).Problem(http.StatusConflict, "org-slug-taken")
}

func TestLookingAHandleUp(t *testing.T) {
	f := api.New(t)
	ana, outsider := f.Person("ana@example.com"), f.Person("outsider@example.com")
	save(ana, platformProfile(ana), api.Object{"handle": "ana-dev", "visibility": "public"}).Is(http.StatusOK)
	public := new(ana.Call(http.MethodPost, "/organizations", api.Object{"name": "Public Labs", "slug": "public-labs", "visibility": "public"}).Read[models.Organization](http.StatusCreated))
	private := f.Org(ana, "secret-labs")
	const logo = "https://cdn.example.com/logo.png"
	ana.Call(http.MethodPost, "/projects", api.Object{"name": "Public App", "brand_slug": "pubapp", "logo_url": logo, "organization_id": public.ID}).Is(http.StatusCreated)
	f.Project(ana, private, "privapp")

	const by = "/profiles/by-handle/"
	for path, tc := range map[string]struct {
		who  *apitest.Client
		want int
	}{
		by + "ana-dev":                        {f.Client, http.StatusOK},
		by + "public-labs":                    {f.Client, http.StatusOK},
		by + "ana-dev?organization=true":      {f.Client, http.StatusNotFound},
		by + "public-labs?organization=false": {f.Client, http.StatusNotFound},
		by + "secret-labs":                    {f.Client, http.StatusNotFound},
		by + "secret-labs?organization=true":  {outsider.Client, http.StatusNotFound},
		by + "secret-labs/projects":           {outsider.Client, http.StatusNotFound},
		by + "nobody-here/projects":           {f.Client, http.StatusNotFound},
	} {
		tc.who.Call(http.MethodGet, path, nil).Is(tc.want)
	}

	person := f.Call(http.MethodGet, by+"ana-dev", nil).Read[models.HandleProfile](http.StatusOK)
	if person.Kind != models.ProfileKindActor || person.ActorID == nil || *person.ActorID != ana.ID {
		t.Errorf("ana-dev is %+v", person)
	}
	org := ana.Call(http.MethodGet, by+"secret-labs?organization=true", nil).Read[models.HandleProfile](http.StatusOK)
	if org.Kind != models.ProfileKindOrganization || org.OrganizationID == nil || *org.OrganizationID != private.ID {
		t.Errorf("secret-labs is %+v", org)
	}
	projects := func(who *apitest.Client, handle string) []models.PublicProject {
		return who.Call(http.MethodGet, by+handle+"/projects", nil).Read[struct{ Items []models.PublicProject }](http.StatusOK).Items
	}
	if got := projects(f.Client, "public-labs"); len(got) != 1 || got[0].LogoURL == nil || *got[0].LogoURL != logo {
		t.Errorf("public-labs has %+v", got)
	}
	if got := projects(ana.Client, "secret-labs"); len(got) != 1 || got[0].Name != "privapp" {
		t.Errorf("secret-labs has %+v", got)
	}
	if got := projects(f.Client, "ana-dev"); len(got) != 0 {
		t.Errorf("ana shows no project, but got %+v", got)
	}

	for handle, want := range map[string]bool{
		"fresh-handle": true, "public-labs": false, "secret-labs": false, "ana-dev": false, "Bad%20Handle!": false, "a": false, "admin": false, "me": false,
	} {
		if got := ana.Call(http.MethodGet, "/profiles/handles/"+handle+":available", nil).Read[models.HandleAvailability](http.StatusOK).Available; got != want {
			t.Errorf("%s is available: %v, want %v", handle, got, want)
		}
	}
}
