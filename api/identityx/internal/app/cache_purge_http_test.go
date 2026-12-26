package app

import (
	"net/http"
	"strings"
	"testing"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
)

// What the edge keeps of a page is thrown away when the page changes: the
// change names a tag the page was kept under.
func TestChangesClearTheCachedPage(t *testing.T) {
	f := newUnifiedFixture(t)
	owner, token := f.signUp(t, "owner@example.com")
	f.giveProject(t, owner)
	_, admin := f.platformAdmin(t, "admin@example.com", models.PlatformRoleAdmin)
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
		{f.path("/profile-schema"), http.MethodPut, f.path("/profile-schema"), token, schema, http.StatusOK},
		{f.path("/legal-documents/terms"), http.MethodPost, f.path("/legal-documents/terms/versions"), token, terms, http.StatusOK},
	} {
		f.want(t, c.method, c.change, c.token, c.body("before"), c.status, "")
		kept := f.want(t, http.MethodGet, c.page, "", "", http.StatusOK, "before").Header()
		if !strings.Contains(kept.Get("CDN-Cache-Control"), "max-age=") {
			t.Errorf("%s isn't kept: %q", c.page, kept.Get("CDN-Cache-Control"))
		}
		cleared := "," + f.want(t, c.method, c.change, c.token, c.body("after"), c.status, "").Header().Get(httpcache.PurgeHeader) + ","
		found := false
		for tag := range strings.SplitSeq(kept.Get(httpcache.TagHeader), ",") {
			found = found || tag != "" && strings.Contains(cleared, ","+tag+",")
		}
		if !found {
			t.Errorf("%s is kept under %q, and changing it clears %q", c.page, kept.Get(httpcache.TagHeader), cleared)
		}
		f.want(t, http.MethodGet, c.page, "", "", http.StatusOK, "after")
	}
}
