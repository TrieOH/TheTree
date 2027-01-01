package profiles_test

import (
	"net/http"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

func platformProfile(who *api.Person) string { return "/actors/" + who.ID.String() + "/profile" }

func projectProfile(project *models.Project, who *api.Person) string {
	return api.ProjectPath(project, "/actors/"+who.ID.String()+"/profile")
}

// save saves somebody's own profile.
func save(who *api.Person, path string, body api.Object) apitest.Answer {
	if body["profile"] == nil {
		body["profile"] = api.Object{}
	}
	return who.Call(http.MethodPut, path, body)
}

// A profile starts private on the platform and public in a project, and stays
// as it is until somebody says otherwise.
func TestVisibilityStaysAsItIs(t *testing.T) {
	f := api.New(t)
	ana, bia := f.Person("ana@example.com"), f.User(f.App.ID, "bia@example.com")
	for _, tc := range []struct {
		who           *api.Person
		path          string
		first, second models.ProfileVisibility
	}{
		{ana, platformProfile(ana), models.ProfileVisibilityPrivate, models.ProfileVisibilityPublic},
		{bia, projectProfile(f.App, bia), models.ProfileVisibilityPublic, models.ProfileVisibilityPrivate},
	} {
		for n, step := range []struct {
			body api.Object
			want models.ProfileVisibility
		}{{api.Object{}, tc.first}, {api.Object{"visibility": tc.second}, tc.second}, {api.Object{}, tc.second}} {
			if got := save(tc.who, tc.path, step.body).Read[models.ActorProfile](http.StatusOK).Visibility; got != step.want {
				t.Errorf("%s, save %d: %s, want %s", *tc.who.Email, n+1, got, step.want)
			}
		}
	}
}

// reads checks whether somebody reads a private profile, in every way there is:
// its path, its handle, and a batch where one more is public.
func reads(t *testing.T, name string, who *apitest.Client, want bool, private *api.Person, path, handle, batch string, among ...uuid.UUID) {
	t.Helper()
	status, some := http.StatusNotFound, 1
	if want {
		status, some = http.StatusOK, 2
	}
	for _, path := range []string{path, "/profiles/by-handle/" + handle, "/profiles/by-handle/" + handle + "?organization=false"} {
		if got := who.Call(http.MethodGet, path, nil); got.Status != status {
			t.Errorf("%s gets %d from %s, want %d", name, got.Status, path, status)
		}
	}
	items := who.Call(http.MethodPost, batch, api.Object{"actor_ids": append(among, private.ID, uuid.New())}).Read[struct{ Items []models.ActorProfile }](http.StatusOK).Items
	if len(items) != some {
		t.Errorf("%s gets %d in a batch, want %d", name, len(items), some)
	}
}

// Whoever shares an organization or a project with somebody sees their private
// profile.
func TestWhoSeesAPrivateProfile(t *testing.T) {
	f := api.New(t)
	ana, public, outsider := f.Person("ana@example.com"), f.Person("public@example.com"), f.Person("outsider@example.com")
	inOrg, inProject, ofProjectsOrg := f.Person("inorg@example.com"), f.Person("inproject@example.com"), f.Person("projectsorg@example.com")
	save(ana, platformProfile(ana), api.Object{"handle": "private-ana"}).Is(http.StatusOK)
	save(public, platformProfile(public), api.Object{"handle": "public-bob", "visibility": "public"}).Is(http.StatusOK)

	f.Join(api.OrgPath(f.Org(ana, "shared-org"), ""), ana, inOrg, models.InvitationRoleMember)
	project := f.Project(ana, nil, "direct")
	f.Join(api.ProjectPath(project, ""), ana, inProject, models.InvitationRoleMember)
	f.Join(api.ProjectPath(f.Project(ofProjectsOrg, f.Org(ofProjectsOrg, "parent-org"), "inorg"), ""), ofProjectsOrg, ana, models.InvitationRoleMember)
	user := f.User(project.ID, "user@example.com")
	save(user, projectProfile(project, user), api.Object{}).Is(http.StatusOK)

	for name, tc := range map[string]struct {
		who  *apitest.Client
		want bool
	}{
		"nobody": {f.Client, false}, "an outsider": {outsider.Client, false}, "themselves": {ana.Client, true},
		"somebody of an organization of theirs": {inOrg.Client, true}, "somebody of a project of theirs": {inProject.Client, true},
		"somebody of the organization of a project of theirs": {ofProjectsOrg.Client, true},
	} {
		reads(t, name, tc.who, tc.want, ana, platformProfile(ana), "private-ana", "/profiles:batch", public.ID, user.ID)
	}
	f.Call(http.MethodGet, platformProfile(public), nil).Is(http.StatusOK)
	f.Call(http.MethodGet, "/profiles/by-handle/public-bob", nil).Is(http.StatusOK)
	f.Call(http.MethodGet, platformProfile(user), nil).Problem(http.StatusNotFound, "not-found") // a project's user
}

func TestWhoSeesAPrivateProfileOfAProject(t *testing.T) {
	f := api.New(t)
	owner, member, outsider := f.Person("owner@example.com"), f.Person("member@example.com"), f.Person("outsider@example.com")
	org := f.Org(owner, "app-org")
	project, other := f.Project(owner, org, "mainapp"), f.Project(owner, nil, "otherapp")
	f.Join(api.ProjectPath(project, ""), owner, member, models.InvitationRoleMember)
	inOrg := f.Person("inorg@example.com")
	f.Join(api.OrgPath(org, ""), owner, inOrg, models.InvitationRoleMember)
	ana, public, user := f.User(project.ID, "ana@example.com"), f.User(project.ID, "public@example.com"), f.User(project.ID, "user@example.com")
	save(ana, projectProfile(project, ana), api.Object{"handle": "private-ana", "visibility": "private"}).Is(http.StatusOK)
	save(public, projectProfile(project, public), api.Object{"handle": "public-bob"}).Is(http.StatusOK)

	for name, tc := range map[string]struct {
		who  *apitest.Client
		want bool
	}{
		"nobody": {f.Client, false}, "another user": {user.Client, false}, "an outsider": {outsider.Client, false},
		"another project's server": {f.WithKey(f.APIKey(t, owner.Token, other.ID)), false},
		"themselves":               {ana.Client, true}, "a member of the project": {member.Client, true}, "a member of its organization": {inOrg.Client, true},
		"the project's server": {f.WithKey(f.APIKey(t, owner.Token, project.ID)), true},
	} {
		reads(t, name, tc.who, tc.want, ana, projectProfile(project, ana), "private-ana", api.ProjectPath(project, "/profiles:batch"), public.ID)
	}
}

func TestSavingSomebodyElsesProfile(t *testing.T) {
	f := api.New(t)
	owner, member := f.AppOwner(), f.Person("member@example.com")
	f.Join(f.Path(""), owner, member, models.InvitationRoleMember)
	ana := f.User(f.App.ID, "ana@example.com")
	elsewhere := f.User(f.Project(owner, nil, "other").ID, "elsewhere@example.com")

	save(member, projectProfile(f.App, ana), api.Object{}).Problem(http.StatusForbidden, "insufficient-role")
	save(owner, projectProfile(f.App, elsewhere), api.Object{}).Problem(http.StatusNotFound, "not-found")
	owner.Call(http.MethodGet, projectProfile(f.App, elsewhere), nil).Problem(http.StatusNotFound, "not-found")
}
