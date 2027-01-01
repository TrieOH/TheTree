package projects_test

import (
	"net/http"
	"testing"
	"uuid"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

func projects(who *api.Person, query string) []models.Project {
	return who.Call(http.MethodGet, "/projects"+query, nil).Read[struct{ Items []models.Project }](http.StatusOK).Items
}

func members(who *api.Person, project string) map[uuid.UUID]models.ProjectMember {
	list := who.Call(http.MethodGet, project+"/members", nil).Read[struct{ Items []models.ProjectMember }](http.StatusOK).Items
	byID := map[uuid.UUID]models.ProjectMember{}
	for _, m := range list {
		byID[m.ActorID] = m
	}
	return byID
}

// A project of an organization belongs to its owner, whoever made it, comes
// with a key to sign tokens, and has no members of its own.
func TestCreatingAProjectInAnOrganization(t *testing.T) {
	f := api.New(t)
	owner, admin := f.Person("ana@example.com"), f.Person("bia@example.com")
	org := f.Org(owner, "testorg")
	f.Join(api.OrgPath(org, ""), owner, admin, models.InvitationRoleAdmin)

	project := f.Project(admin, org, "proj")
	if project.OrganizationID == nil || *project.OrganizationID != org.ID || project.OwnerID != owner.ID {
		t.Errorf("created = %+v, want it in the organization, its owner's", project)
	}
	// Whoever runs the organization runs its projects, without being in them.
	other := f.Person("other-admin@example.com")
	f.Join(api.OrgPath(org, ""), owner, other, models.InvitationRoleAdmin)
	other.Call(http.MethodPatch, api.ProjectPath(project, ""), api.Object{"name": "Renamed"}).Is(http.StatusOK)
	if n := f.Database.Count(t, `crypto_keys WHERE project_id = $1 AND status = 'active' AND expires_at IS NOT NULL`, project.ID); n != 1 {
		t.Errorf("%d signing keys that expire, want 1", n)
	}
	if n := f.Database.Count(t, `project_members WHERE project_id = $1`, project.ID); n != 0 {
		t.Errorf("%d members of its own, want none", n)
	}
	if list := projects(owner, "?organization_id="+org.ID.String()); len(list) != 1 || list[0].ID != project.ID {
		t.Errorf("the organization's = %+v, want the new one", list)
	}
	if list := projects(owner, ""); len(list) != 0 {
		t.Errorf("the owner's personal ones = %+v, want none", list)
	}
}

func transfer(by *api.Person, project string, to api.Object) apitest.Answer {
	return by.Call(http.MethodPost, project+":transfer", to)
}

func toOrg(org *models.Organization) api.Object { return api.Object{"target_organization_id": org.ID} }
func toPerson(who *api.Person) api.Object       { return api.Object{"target_actor_id": who.ID} }

func TestWhoTransfersAndDeletesAProject(t *testing.T) {
	f := api.New(t)
	owner, second, target := f.Person("ana@example.com"), f.Person("bia@example.com"), f.Person("caio@example.com")
	project := api.ProjectPath(f.Project(owner, nil, "acmeapp"), "")
	f.Join(project, owner, second, models.InvitationRoleOwner)

	transfer(owner, project, api.Object{}).Problem(http.StatusBadRequest, "invalid-transfer-target")
	both := toPerson(target)
	both["target_organization_id"] = uuid.New()
	transfer(owner, project, both).Problem(http.StatusBadRequest, "invalid-transfer-target")
	transfer(owner, project, toPerson(owner)).Problem(http.StatusBadRequest, "cannot-transfer-to-self")
	// An owner, but not the one it belongs to.
	transfer(second, project, toPerson(target)).Problem(http.StatusForbidden, "insufficient-role")
	second.Call(http.MethodDelete, project, nil).Problem(http.StatusForbidden, "insufficient-role")
}

// A project goes from a person to an organization, to another, back to a person,
// and to another one. Who has access follows it each time.
func TestTransferringAProject(t *testing.T) {
	f := api.New(t)
	alice, bob, carol, dave := f.Person("alice@example.com"), f.Person("bob@example.com"), f.Person("carol@example.com"), f.Person("dave@example.com")
	created := f.Project(alice, nil, "travels")
	project := api.ProjectPath(created, "")
	f.Join(project, alice, bob, models.InvitationRoleMember)
	f.Join(project, alice, carol, models.InvitationRoleMember)
	carol.Call(http.MethodPost, project+":leave", nil).Is(http.StatusNoContent)

	alpha, beta := f.Org(alice, "org-alpha"), f.Org(dave, "org-beta")
	f.Join(api.OrgPath(alpha, ""), alice, bob, models.InvitationRoleMember)

	// It takes an admin of where it goes.
	transfer(alice, project, toOrg(beta)).Problem(http.StatusNotFound, "not-found")
	f.Join(api.OrgPath(beta, ""), dave, alice, models.InvitationRoleMember)
	transfer(alice, project, toOrg(beta)).Problem(http.StatusForbidden, "insufficient-role")

	got := transfer(alice, project, toOrg(alpha)).Read[models.Project](http.StatusOK)
	if got.OrganizationID == nil || *got.OrganizationID != alpha.ID || got.OwnerID != alice.ID {
		t.Fatalf("in the first organization = %+v", got)
	}
	// Bob is a member through the organization now, and only through it.
	if m := members(alice, project); !m[bob.ID].Inherited || len(m) != 2 {
		t.Errorf("members = %+v, want alice and bob, inherited", m)
	}
	bob.Call(http.MethodPost, project+":leave", nil).Problem(http.StatusBadRequest, "not-direct-project-member")

	dave.Call(http.MethodPatch, api.OrgPath(beta, "/members/"+alice.ID.String()), api.Object{"role": "admin"}).Is(http.StatusOK)
	got = transfer(alice, project, toOrg(beta)).Read[models.Project](http.StatusOK)
	if got.OrganizationID == nil || *got.OrganizationID != beta.ID || got.OwnerID != dave.ID {
		t.Fatalf("in the second organization = %+v, want it to be dave's", got)
	}
	bob.Call(http.MethodGet, project, nil).Problem(http.StatusForbidden, "insufficient-role")

	got = transfer(dave, project, toPerson(alice)).Read[models.Project](http.StatusOK)
	if m := members(alice, project)[alice.ID]; got.OrganizationID != nil || got.OwnerID != alice.ID || m.Role != models.ProjectRoleOwner || m.Inherited {
		t.Fatalf("back to alice = %+v, who is %+v", got, m)
	}

	got = transfer(alice, project, toPerson(bob)).Read[models.Project](http.StatusOK)
	if m := members(bob, project); got.OwnerID != bob.ID || m[bob.ID].Role != models.ProjectRoleOwner || len(m) != 1 {
		t.Errorf("to bob = %+v, with members %+v, want only him", got, m)
	}
	alice.Call(http.MethodGet, project, nil).Problem(http.StatusForbidden, "insufficient-role")
}

// Nothing of a deleted project works anymore, and its domain is free at once.
func TestDeletingAProject(t *testing.T) {
	f := api.New(t)
	ana := f.Person("ana@example.com")
	created := f.Project(ana, nil, "doomed")
	project := api.ProjectPath(created, "")
	// Proving a domain takes DNS, which the domains tests are about.
	verify := func(project *models.Project) {
		f.Exec(`UPDATE projects SET domain = 'reusable.example.com', domain_token = id::text, domain_verified_at = now() WHERE id = $1`, project.ID)
	}
	verify(created)
	f.Register(t, "user@example.com", api.Password, &created.ID)
	key := f.WithKey(f.APIKey(t, ana.Token, created.ID))
	key.Call(http.MethodGet, project+"/actors", nil).Is(http.StatusOK)
	invitation := ana.Call(http.MethodPost, project+"/invitations", api.Object{"email": "invitee@example.com", "role": "member"}).ID()

	ana.Call(http.MethodDelete, project, nil).Is(http.StatusNoContent)

	for _, rest := range []string{"", "/members"} {
		ana.Call(http.MethodGet, project+rest, nil).Problem(http.StatusNotFound, "not-found")
	}
	if list := projects(ana, ""); len(list) != 0 {
		t.Errorf("projects = %+v, want none", list)
	}
	key.Call(http.MethodGet, project+"/actors", nil).Problem(http.StatusUnauthorized, "invalid-api-key")
	api.WantProblem(t, f.Login(t, "user@example.com", api.Password, &created.ID), http.StatusNotFound, "not-found")
	if got := f.Database.One[string](t, `SELECT status FROM invitations WHERE id = $1`, invitation); got != "revoked" {
		t.Errorf("its invitation is %s, want revoked", got)
	}
	verify(f.Project(ana, nil, "replacement"))
}
