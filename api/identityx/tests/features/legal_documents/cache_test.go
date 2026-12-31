package legal_documents_test

import (
	"net/http"
	"strings"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
)

// What the edge keeps of a page is thrown away when the page changes: the
// change names a tag the page was kept under.
func TestChangesClearTheCachedPage(t *testing.T) {
	f := api.New(t)
	owner, token := f.SignUp(t, "owner@example.com")
	f.GiveProject(t, owner)
	_, admin := f.PlatformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
	schema := func(field string) string {
		return `{"active":true,"schema":{"type":"object","properties":{"` + field + `":{"type":"string"}}}}`
	}
	terms := func(content string) string {
		return `{"change":"major","summary":"Changed.","content":"` + content + `","affected_users":0}`
	}
	for _, c := range []struct {
		page, method, change, token string
		body                        func(string) string
		status                      int
	}{
		{"/profile-schema", http.MethodPut, "/profile-schema", admin, schema, http.StatusOK},
		{f.Path("/profile-schema"), http.MethodPut, f.Path("/profile-schema"), token, schema, http.StatusOK},
		{f.Path("/legal-documents/terms"), http.MethodPost, f.Path("/legal-documents/terms/versions"), token, terms, http.StatusOK},
	} {
		f.Want(t, c.method, c.change, c.token, c.body("before"), c.status, "")
		kept := f.Want(t, http.MethodGet, c.page, "", "", http.StatusOK, "before").Header()
		if !strings.Contains(kept.Get("CDN-Cache-Control"), "max-age=") {
			t.Errorf("%s isn't kept: %q", c.page, kept.Get("CDN-Cache-Control"))
		}
		cleared := "," + f.Want(t, c.method, c.change, c.token, c.body("after"), c.status, "").Header().Get(httpcache.PurgeHeader) + ","
		found := false
		for tag := range strings.SplitSeq(kept.Get(httpcache.TagHeader), ",") {
			found = found || tag != "" && strings.Contains(cleared, ","+tag+",")
		}
		if !found {
			t.Errorf("%s is kept under %q, and changing it clears %q", c.page, kept.Get(httpcache.TagHeader), cleared)
		}
		f.Want(t, http.MethodGet, c.page, "", "", http.StatusOK, "after")
	}
}
