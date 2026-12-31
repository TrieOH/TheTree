package organizations_test

import (
	"net/http"
	"slices"
	"testing"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

const pfp = "https://cdn.example.com/org.png"

func TestCreatingAnOrganization(t *testing.T) {
	f := api.New(t)
	ana := f.Person("ana@example.com")
	org := ana.Call(http.MethodPost, "/organizations", api.Object{"name": "TrieOH Labs", "slug": "trieoh-labs", "pfp_url": pfp, "visibility": "public"}).
		Read[models.Organization](http.StatusCreated)
	if org.OwnerID != ana.ID || org.PfpURL == nil || *org.PfpURL != pfp || org.Visibility != models.ProfileVisibilityPublic {
		t.Errorf("created = %+v", org)
	}
	for _, slug := range []string{"Bad Slug!", "admin"} { // admin is reserved
		ana.Call(http.MethodPost, "/organizations", api.Object{"name": "My Org", "slug": slug}).Problem(http.StatusBadRequest, "validation")
	}
	ana.Call(http.MethodPost, "/organizations", api.Object{"name": "Another", "slug": "trieoh-labs"}).Problem(http.StatusConflict, "org-slug-taken")
}

func TestWhoSeesAnOrganization(t *testing.T) {
	f := api.New(t)
	owner, member, stranger := f.Person("ana@example.com"), f.Person("bia@example.com"), f.Person("eva@example.com")
	org := f.Org(owner, "trieoh-labs")
	path := api.OrgPath(org, "")
	f.Join(path, owner, member, models.InvitationRoleMember)

	if got := member.Call(http.MethodGet, path, nil).Read[models.Organization](http.StatusOK); got.Slug != "trieoh-labs" {
		t.Errorf("a member sees %+v", got)
	}
	stranger.Call(http.MethodGet, path, nil).Problem(http.StatusNotFound, "not-found")

	list := mine(member)
	if len(list) != 1 || list[0].ID != org.ID || list[0].Role != models.OrganizationRoleMember || list[0].Slug != "trieoh-labs" {
		t.Errorf("a member's = %+v", list)
	}
	if list = mine(stranger); len(list) != 0 {
		t.Errorf("a stranger's = %+v, want none", list)
	}
}

func mine(who *api.Person) []models.MyOrganization {
	return who.Call(http.MethodGet, "/me/organizations", nil).Read[struct{ Items []models.MyOrganization }](http.StatusOK).Items
}

func TestUpdatingAnOrganization(t *testing.T) {
	f := api.New(t)
	owner, member := f.Person("ana@example.com"), f.Person("bia@example.com")
	path := api.OrgPath(f.Org(owner, "trieoh-labs"), "")
	f.Join(path, owner, member, models.InvitationRoleMember)
	member.Call(http.MethodPatch, path, api.Object{"name": "Mine"}).Problem(http.StatusForbidden, "insufficient-role")

	patch := func(body api.Object) models.Organization {
		t.Helper()
		return owner.Call(http.MethodPatch, path, body).Read[models.Organization](http.StatusOK)
	}
	org := patch(api.Object{"name": "TrieOH Core", "slug": "trieoh-core", "visibility": "private", "pfp_url": pfp})
	if org.Name != "TrieOH Core" || org.Slug != "trieoh-core" || org.Visibility != models.ProfileVisibilityPrivate || org.PfpURL == nil || *org.PfpURL != pfp {
		t.Errorf("updated = %+v", org)
	}
	if org = patch(api.Object{"name": "TrieOH"}); org.PfpURL == nil || org.Slug != "trieoh-core" {
		t.Errorf("what was left out = %+v, want it to stay", org)
	}
	if org = patch(api.Object{"pfp_url": nil}); org.PfpURL != nil {
		t.Errorf("a picture sent as null = %+v, want none", org)
	}
}

func TestAnOrganizationsProfile(t *testing.T) {
	f := api.New(t)
	owner := f.Person("ana@example.com")
	path := api.OrgPath(f.Org(owner, "trieoh-labs"), "")
	owner.Call(http.MethodPatch, path, api.Object{"pfp_url": pfp}).Is(http.StatusOK)

	save := func(profile api.Object) apitest.Answer {
		return owner.Call(http.MethodPut, path+"/profile", api.Object{"profile": profile})
	}
	save(api.Object{"unknown_field": true}).Problem(http.StatusBadRequest, "profile-schema-violation")
	saved := save(api.Object{
		"description": "Building developer tools", "website": "https://trieoh.com", "location": "Sao Paulo", "contact_email": "hello@trieoh.com",
		"socials": api.Object{"github": "TrieOH", "x": "trieoh"},
	}).Read[models.OrganizationProfile](http.StatusOK)
	if saved.SchemaVersion != 1 || saved.Outdated || saved.PfpURL == nil || *saved.PfpURL != pfp {
		t.Errorf("saved = %+v", saved)
	}
}

func transfer(by *api.Person, path string, to *api.Person) apitest.Answer {
	return by.Call(http.MethodPost, path+":transfer-ownership", api.Object{"new_owner_id": to.ID})
}

func TestTransferringAnOrganization(t *testing.T) {
	f := api.New(t)
	owner, second, next, stranger := f.Person("ana@example.com"), f.Person("bia@example.com"), f.Person("caio@example.com"), f.Person("eva@example.com")
	org := f.Org(owner, "trieoh-labs")
	path := api.OrgPath(org, "")
	f.Join(path, owner, second, models.InvitationRoleOwner)
	f.Join(path, owner, next, models.InvitationRoleAdmin)
	project := api.ProjectPath(f.Project(owner, org, "orgchild"), "")

	transfer(second, path, next).Problem(http.StatusForbidden, "insufficient-role") // an owner, but not the one it belongs to
	transfer(owner, path, owner).Problem(http.StatusBadRequest, "cannot-transfer-to-self")
	transfer(owner, path, stranger).Problem(http.StatusBadRequest, "not-org-member")

	if got := transfer(owner, path, next).Read[models.Organization](http.StatusOK); got.OwnerID != next.ID {
		t.Errorf("transferred = %+v, want it to be the next owner's", got)
	}
	if got := mine(next); len(got) != 1 || got[0].Role != models.OrganizationRoleOwner {
		t.Errorf("the new owner's = %+v, want them as owner", got)
	}
	if got := next.Call(http.MethodGet, project, nil).Read[models.Project](http.StatusOK); got.OwnerID != next.ID {
		t.Errorf("its project = %+v, want it to follow", got)
	}
}

func TestDeletingAnOrganization(t *testing.T) {
	f := api.New(t)
	owner, second := f.Person("ana@example.com"), f.Person("bia@example.com")
	org := f.Org(owner, "acme-org")
	path := api.OrgPath(org, "")
	f.Join(path, owner, second, models.InvitationRoleOwner)
	project := api.ProjectPath(f.Project(owner, org, "orgchild"), "")

	second.Call(http.MethodDelete, path, nil).Problem(http.StatusForbidden, "insufficient-role")
	owner.Call(http.MethodDelete, path, nil).Problem(http.StatusConflict, "org-has-active-projects")
	log := owner.Call(http.MethodGet, path+"/audit-log", nil).Read[models.AuditEntryList](http.StatusOK)
	if e := log.Items[0]; e.Action != models.AuditOrganizationDeleted || e.Outcome != models.AuditFailure {
		t.Errorf("the newest entry = %+v, want the refused delete", e)
	}

	invitation := owner.Call(http.MethodPost, path+"/invitations", api.Object{"email": "invitee@trieoh.com", "role": "member"}).ID()
	owner.Call(http.MethodDelete, project, nil).Is(http.StatusNoContent)
	owner.Call(http.MethodDelete, path, nil).Is(http.StatusNoContent)

	if got := f.Database.One[string](t, `SELECT status FROM invitations WHERE id = $1`, invitation); got != "revoked" {
		t.Errorf("its invitation is %s, want revoked", got)
	}
	for _, rest := range []string{"", "/members"} {
		owner.Call(http.MethodGet, path+rest, nil).Problem(http.StatusNotFound, "not-found")
	}
	if slices.ContainsFunc(mine(owner), func(o models.MyOrganization) bool { return o.ID == org.ID }) {
		t.Error("the owner still has it")
	}
	// Its handle is free at once.
	if again := f.Org(owner, "acme-org"); again.ID == org.ID {
		t.Error("the same organization came back")
	}
}
