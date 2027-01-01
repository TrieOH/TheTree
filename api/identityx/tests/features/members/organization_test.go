package members_test

import (
	"maps"
	"net/http"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

// nobody is a role that isn't one: they aren't a member.
const nobody models.InvitationRole = ""

type orgFixture struct {
	*api.API

	org                   *models.Organization
	path                  string // the organization's
	owner, caller, target *api.Person
}

// newOrg is an organization with a caller and a target, who have those roles in
// it.
func newOrg(t *testing.T, caller, target models.InvitationRole) *orgFixture {
	t.Helper()
	f := &orgFixture{API: api.New(t)}
	f.owner, f.caller, f.target = f.Person("theowner@trieoh.com"), f.Person("caller@trieoh.com"), f.Person("target@trieoh.com")
	f.org = f.Org(f.owner, "acme")
	f.path = api.OrgPath(f.org, "")
	for who, role := range map[*api.Person]models.InvitationRole{f.caller: caller, f.target: target} {
		if role != nobody {
			f.Join(f.path, f.owner, who, role)
		}
	}
	return f
}

// remove, setRole and leave are what somebody does to a member of a place, an
// organization or a project.
func remove(by *api.Person, place string, who *api.Person) apitest.Answer {
	return by.Call(http.MethodDelete, place+"/members", api.Object{"actor_email": who.Email})
}

func setRole(by *api.Person, place string, who *api.Person, role models.InvitationRole) apitest.Answer {
	return by.Call(http.MethodPatch, place+"/members/"+who.ID.String(), api.Object{"role": role})
}

func leave(who *api.Person, place string) apitest.Answer {
	return who.Call(http.MethodPost, place+":leave", nil)
}

func TestWhoRemovesAnOrgMember(t *testing.T) {
	for name, c := range map[string]struct {
		caller, target models.InvitationRole
		status         int
		problem        string
	}{
		"an admin, another admin": {models.InvitationRoleAdmin, models.InvitationRoleAdmin, http.StatusForbidden, "insufficient-role"},
		"a member":                {models.InvitationRoleMember, nobody, http.StatusForbidden, "insufficient-role"},
		"a stranger":              {nobody, nobody, http.StatusNotFound, "not-found"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOrg(t, c.caller, c.target)
			remove(f.caller, f.path, f.target).Problem(c.status, c.problem)
		})
	}

	f := newOrg(t, models.InvitationRoleAdmin, models.InvitationRoleMember)
	remove(f.caller, f.path, f.target).Is(http.StatusNoContent)
	f.target.Call(http.MethodGet, f.path, nil).Problem(http.StatusNotFound, "not-found")
}

// Nobody learns that an organization or a person exists: to a stranger, it's
// as if the organization weren't there.
func TestAStrangerLearnsNothingOfAnOrg(t *testing.T) {
	f := newOrg(t, nobody, nobody)
	for _, path := range []string{f.path, "/organizations/" + uuid.New().String()} {
		f.caller.Call(http.MethodGet, path+"/members", nil).Problem(http.StatusNotFound, "not-found")
		remove(f.caller, path, f.target).Problem(http.StatusNotFound, "not-found")
		setRole(f.caller, path, f.target, models.InvitationRoleAdmin).Problem(http.StatusNotFound, "not-found")
		leave(f.caller, path).Problem(http.StatusNotFound, "not-found")
	}
}

func TestWhoChangesAnOrgMembersRole(t *testing.T) {
	const member, admin, owner = models.InvitationRoleMember, models.InvitationRoleAdmin, models.InvitationRoleOwner
	target := func(f *orgFixture) *api.Person { return f.target }
	for name, c := range map[string]struct {
		caller, target models.InvitationRole
		whose          func(*orgFixture) *api.Person
		to             models.InvitationRole
		status         int
		problem        string
	}{
		"a member":                             {member, member, target, admin, http.StatusForbidden, "insufficient-role"},
		"their own":                            {admin, admin, func(f *orgFixture) *api.Person { return f.caller }, member, http.StatusBadRequest, "cannot-change-own-role"},
		"the organization's owner's":           {owner, owner, func(f *orgFixture) *api.Person { return f.owner }, admin, http.StatusBadRequest, "cannot-demote-org-owner"},
		"of somebody who isn't in it":          {admin, nobody, target, admin, http.StatusBadRequest, "not-org-member"},
		"an admin, to owner":                   {admin, member, target, owner, http.StatusForbidden, "insufficient-role"},
		"an admin, of one of the other owners": {admin, owner, target, admin, http.StatusForbidden, "insufficient-role"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOrg(t, c.caller, c.target)
			setRole(f.caller, f.path, c.whose(f), c.to).Problem(c.status, c.problem)
		})
	}

	f := newOrg(t, admin, member)
	changed := setRole(f.caller, f.path, f.target, admin).Read[models.OrganizationMember](http.StatusOK)
	if changed.Role != models.OrganizationRoleAdmin || changed.Email == nil || *changed.Email != *f.target.Email {
		t.Errorf("changed = %+v, want the target, an admin", changed)
	}
	if got := orgMembers(f)[f.target.ID]; got.Role != models.OrganizationRoleAdmin {
		t.Errorf("listed = %+v, want an admin", got)
	}
}

func TestLeavingAnOrg(t *testing.T) {
	f := newOrg(t, models.InvitationRoleMember, nobody)
	leave(f.owner, f.path).Problem(http.StatusBadRequest, "owner-cannot-leave-org")
	leave(f.caller, f.path).Is(http.StatusNoContent)
	f.caller.Call(http.MethodGet, f.path, nil).Problem(http.StatusNotFound, "not-found")
}

func TestOrgMembersComeWithTheirProfile(t *testing.T) {
	f := newOrg(t, models.InvitationRoleMember, nobody)
	const pfp = "https://cdn.example.com/owner.png"
	profile(f.owner, api.Object{"handle": "the-owner", "pfp_url": pfp})
	profile(f.caller, api.Object{"handle": "the-caller"})

	got := orgMembers(f)
	if m := got[f.owner.ID]; !is(m.Email, *f.owner.Email) || !is(m.Handle, "the-owner") || !is(m.PfpURL, pfp) || m.Role != models.OrganizationRoleOwner {
		t.Errorf("owner = %+v", m)
	}
	if m := got[f.caller.ID]; !is(m.Email, *f.caller.Email) || !is(m.Handle, "the-caller") || m.Role != models.OrganizationRoleMember {
		t.Errorf("member = %+v", m)
	}
}

// profile gives somebody a profile.
func profile(who *api.Person, more api.Object) {
	body := api.Object{"visibility": "public", "profile": api.Object{}}
	maps.Copy(body, more)
	who.Call(http.MethodPut, "/actors/"+who.ID.String()+"/profile", body).Is(http.StatusOK)
}

func is(got *string, want string) bool { return got != nil && *got == want }

func orgMembers(f *orgFixture) map[uuid.UUID]models.OrganizationMember {
	list := f.owner.Call(http.MethodGet, f.path+"/members", nil).Read[struct{ Items []models.OrganizationMember }](http.StatusOK)
	byID := map[uuid.UUID]models.OrganizationMember{}
	for _, m := range list.Items {
		byID[m.ActorID] = m
	}
	return byID
}
