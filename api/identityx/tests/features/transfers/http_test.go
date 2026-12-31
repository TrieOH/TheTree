package transfers_test

import (
	"net/http"
	"testing"
	"time"

	"IdentityX/internal/testsetup/api"
	"IdentityX/models"
	"lib/testing/apitest"
)

type fixture struct {
	*api.API

	// ana owns project and org, which bia is an admin of. caio is nobody.
	ana, bia, caio *api.Person
	project        *models.Project
	org            *models.Organization
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{API: api.New(t)}
	f.ana, f.bia, f.caio = f.Person("ana@example.com"), f.Person("bia@example.com"), f.Person("caio@example.com")
	f.project = f.Project(f.ana, nil, "anaproject")
	f.org = f.Org(f.ana, "anaorg")
	f.Join(api.OrgPath(f.org, ""), f.ana, f.bia, models.InvitationRoleAdmin)
	return f
}

// require publishes the agreement and turns the switch on. A project made from
// then on needs who answers for it.
func (f *fixture) require() {
	f.PublishAgreement(f.T, 1, time.Now().Add(-time.Hour))
	f.RequireLegal()
}

func (f *fixture) give(project *models.Project, to api.Object) *models.TransferredProject {
	f.T.Helper()
	return new(f.ana.Call(http.MethodPost, api.ProjectPath(project, ":transfer"), to).Read[models.TransferredProject](http.StatusOK))
}

func (f *fixture) offer(project *models.Project, to *api.Person) *models.OwnershipTransfer {
	f.T.Helper()
	res := f.give(project, api.Object{"target_actor_id": to.ID})
	if res.PendingTransfer == nil || res.OwnerID != f.ana.ID {
		f.T.Fatalf("it must wait for the new owner: %+v", res)
	}
	return res.PendingTransfer
}

func (f *fixture) owner(project *models.Project) string {
	f.T.Helper()
	return f.Database.One[string](f.T, `SELECT owner_id::text FROM projects WHERE id = $1`, project.ID)
}

// identify says who answers for a project, a person or a company.
func (f *fixture) identify(project *models.Project, taxID string) {
	f.T.Helper()
	f.ana.Call(http.MethodPut, api.ProjectPath(project, "/legal-identity"), api.Object{"legal_name": "Ana", "tax_id": taxID}).Is(http.StatusOK)
}

const cpf, cnpj = "529.982.247-25", "11.222.333/0001-81"

func (f *fixture) told(who *api.Person, kind string) []models.Notification {
	f.T.Helper()
	return who.Call(http.MethodGet, "/me/notifications?kind="+kind, nil).Read[models.NotificationList](http.StatusOK).Items
}

func accept(who *api.Person, offered *models.OwnershipTransfer) apitest.Answer {
	return who.Call(http.MethodPost, "/transfers/"+offered.ID.String()+":accept", api.Object{"agreement_version": "1.0"})
}

func decline(who *api.Person, offered *models.OwnershipTransfer) apitest.Answer {
	return who.Call(http.MethodPost, "/transfers/"+offered.ID.String()+":decline", nil)
}

func mine(who *api.Person) []models.OwnershipTransfer {
	return who.Call(http.MethodGet, "/me/transfers", nil).Read[struct{ Items []models.OwnershipTransfer }](http.StatusOK).Items
}

func TestTransferWaitsForTheNewOwner(t *testing.T) {
	f := newFixture(t)
	f.identify(f.project, cnpj)
	f.Exec(`UPDATE projects SET agreement_migrated_at = NOW(), show_on_profile = TRUE WHERE id = $1`, f.project.ID)
	f.require()
	path := api.ProjectPath(f.project, "/transfer")
	offered := f.offer(f.project, f.bia)

	// Only the new owner sees the offer, and can answer it.
	theirs := mine(f.bia)
	if len(theirs) != 1 || theirs[0].ID != offered.ID || theirs[0].Name != f.project.Name || time.Until(theirs[0].ExpiresAt) < 6*24*time.Hour {
		t.Fatalf("theirs: %+v", theirs)
	}
	if len(f.told(f.bia, models.NotificationTransferOffered)) != 1 {
		t.Error("they weren't told")
	}
	for _, other := range []*api.Person{f.ana, f.caio} {
		if list := mine(other); len(list) != 0 {
			t.Errorf("somebody else's: %+v", list)
		}
		accept(other, offered).Problem(http.StatusNotFound, "not-found")
		decline(other, offered).Problem(http.StatusNotFound, "not-found")
	}
	f.caio.Call(http.MethodGet, path, nil).Problem(http.StatusForbidden, "insufficient-role")
	if seen := f.ana.Call(http.MethodGet, path, nil).Read[models.OwnershipTransfer](http.StatusOK); seen.ID != offered.ID {
		t.Errorf("the owner sees %+v", seen)
	}
	f.ana.Call(http.MethodPost, api.ProjectPath(f.project, ":transfer"), api.Object{"target_actor_id": f.caio.ID}).
		Problem(http.StatusConflict, "transfer-already-pending")

	// Accepting takes a tick for this project.
	f.bia.Call(http.MethodPost, "/transfers/"+offered.ID.String()+":accept", api.Object{}).Problem(http.StatusBadRequest, "legal-acceptance-required")
	if f.owner(f.project) != f.ana.ID.String() {
		t.Fatal("the old owner stays until then")
	}
	accepted := accept(f.bia, offered).Read[models.OwnershipTransfer](http.StatusOK)
	if accepted.Status != models.TransferAccepted || accepted.RespondedAt == nil || f.owner(f.project) != f.bia.ID.String() {
		t.Fatalf("accepted: %+v", accepted)
	}
	if n := f.Database.Count(t, `legal_acceptances WHERE actor_id = $1 AND source = 'ownership_transfer'`, f.bia.ID); n != 1 {
		t.Errorf("%d acceptances", n)
	}
	f.ana.Call(http.MethodGet, api.ProjectPath(f.project, ""), nil).Problem(http.StatusForbidden, "insufficient-role")
	if len(f.told(f.ana, models.NotificationTransferAccepted)) != 1 {
		t.Error("the old owner wasn't told")
	}
	accept(f.bia, offered).Problem(http.StatusConflict, "transfer-not-pending")

	f.wantFreshStart()
}

// wantFreshStart checks that what came with the old owner went with them, and
// what the log has of it.
func (f *fixture) wantFreshStart() {
	t := f.T
	t.Helper()
	if n := f.Database.Count(t, `project_legal_identities`); n != 0 {
		t.Error("the new owner answers under the old one's name")
	}
	if n := f.Database.Count(t, `projects WHERE id = $1 AND agreement_migrated_at IS NULL AND NOT show_on_profile`, f.project.ID); n != 1 {
		t.Error("the project kept the old owner's agreement or choice")
	}
	var log []string
	for _, e := range f.bia.Call(http.MethodGet, api.ProjectPath(f.project, "/audit-log"), nil).Read[models.AuditEntryList](http.StatusOK).Items {
		if e.Action == models.AuditProjectTransferOffered || e.Action == models.AuditProjectTransferred {
			log = append(log, string(e.Action)+" "+string(e.Outcome))
		}
	}
	if len(log) != 3 || log[0] != "project.transferred success" || log[1] != "project.transfer_offered failure" || log[2] != "project.transfer_offered success" {
		t.Errorf("log = %v, want the transfer, the refused second offer, and the offer", log)
	}
}

func TestTransferDeclinedCancelledExpired(t *testing.T) {
	f := newFixture(t)
	f.require()
	path := api.ProjectPath(f.project, "/transfer")
	expire := func(offered *models.OwnershipTransfer) {
		f.Exec(`UPDATE ownership_transfers SET expires_at = NOW() WHERE id = $1`, offered.ID)
	}

	declined := decline(f.bia, f.offer(f.project, f.bia)).Read[models.OwnershipTransfer](http.StatusOK)
	if declined.Status != models.TransferDeclined || len(f.told(f.ana, models.NotificationTransferDeclined)) != 1 {
		t.Errorf("declined: %+v", declined)
	}

	offered := f.offer(f.project, f.bia)
	f.bia.Call(http.MethodDelete, path, nil).Problem(http.StatusForbidden, "insufficient-role")
	f.ana.Call(http.MethodDelete, path, nil).Is(http.StatusNoContent)
	accept(f.bia, offered).Problem(http.StatusConflict, "transfer-not-pending")
	f.ana.Call(http.MethodDelete, path, nil).Problem(http.StatusNotFound, "not-found")

	// An expired one can't be accepted, and stands in nobody's way.
	offered = f.offer(f.project, f.bia)
	expire(offered)
	accept(f.bia, offered).Problem(http.StatusConflict, "transfer-not-pending")
	expire(f.offer(f.project, f.caio))
	f.RunJob(t, "transfers.expire")
	if n := f.Database.Count(t, `ownership_transfers WHERE status = 'expired'`); n != 2 {
		t.Errorf("%d expired", n)
	}
	if n := f.told(f.caio, models.NotificationTransferOffered); len(n) != 1 || n[0].ReadAt == nil {
		t.Errorf("the notification of an expired transfer stays open: %+v", n)
	}
	if f.owner(f.project) != f.ana.ID.String() {
		t.Error("the project moved")
	}

	// Deleting the project takes the offer with it.
	f.offer(f.project, f.bia)
	f.ana.Call(http.MethodDelete, api.ProjectPath(f.project, ""), nil).Is(http.StatusNoContent)
	if list := mine(f.bia); len(list) != 0 {
		t.Errorf("still pending: %+v", list)
	}
}

// Nobody is asked while the switch is off, nothing is published, or the
// owner stays the same.
func TestImmediateTransfers(t *testing.T) {
	f := newFixture(t)
	second, third := f.Project(f.ana, nil, "second"), f.Project(f.ana, nil, "third")
	f.identify(third, cpf)
	f.Exec(`UPDATE projects SET agreement_migrated_at = NOW() WHERE id = $1`, third.ID)

	if moved := f.give(f.project, api.Object{"target_actor_id": f.bia.ID}); moved.PendingTransfer != nil || moved.OwnerID != f.bia.ID {
		t.Fatalf("nothing published: %+v", moved)
	}

	f.PublishAgreement(t, 1, time.Now().Add(-time.Hour))
	if moved := f.give(second, api.Object{"target_actor_id": f.bia.ID}); moved.OwnerID != f.bia.ID || len(f.told(f.bia, models.NotificationLegalPublished)) != 1 {
		t.Error("moved without telling the new owner there is something to accept")
	}

	f.RequireLegal()
	if moved := f.give(third, api.Object{"target_organization_id": f.org.ID}); moved.PendingTransfer != nil || moved.OrganizationID == nil {
		t.Errorf("into one's own organization: %+v", moved)
	}
	if moved := f.give(third, api.Object{"target_actor_id": f.ana.ID}); moved.PendingTransfer != nil || moved.OrganizationID != nil {
		t.Errorf("and back: %+v", moved)
	}
	if n := f.Database.Count(t, `project_legal_identities i JOIN projects p ON p.id = i.project_id WHERE p.agreement_migrated_at IS NOT NULL`); n != 1 {
		t.Error("moving between one's own places changes nothing about who answers for it")
	}
}

func TestTransferToAnOrganization(t *testing.T) {
	f := newFixture(t)
	biaOrg := f.Org(f.bia, "biaorg")
	path := api.OrgPath(biaOrg, "")
	f.Join(path, f.bia, f.ana, models.InvitationRoleAdmin)
	f.require()

	res := f.give(f.project, api.Object{"target_organization_id": biaOrg.ID})
	if res.PendingTransfer == nil || res.PendingTransfer.ToOwnerID != f.bia.ID {
		t.Fatalf("it's the organization's owner who accepts: %+v", res)
	}
	// The organization gets another owner at the same moment, and the offer is
	// still there: a request takes the offers into it back.
	own := func(who *api.Person) {
		f.Exec(`UPDATE organizations SET owner_id = $1 WHERE id = $2`, who.ID, biaOrg.ID)
	}
	own(f.caio)
	accept(f.bia, res.PendingTransfer).Problem(http.StatusConflict, "transfer-not-pending")
	if n := f.Database.Count(t, `legal_acceptances`); n != 0 {
		t.Error("a transfer that fails leaves no acceptance")
	}
	own(f.bia)

	accept(f.bia, res.PendingTransfer).Is(http.StatusOK)
	moved := f.bia.Call(http.MethodGet, api.ProjectPath(f.project, ""), nil).Read[models.Project](http.StatusOK)
	if moved.OwnerID != f.bia.ID || moved.OrganizationID == nil || *moved.OrganizationID != biaOrg.ID {
		t.Errorf("moved to %+v", moved)
	}
}

func TestOrganizationTransfer(t *testing.T) {
	f := newFixture(t)
	empty := f.Org(f.ana, "emptyorg")
	f.Join(api.OrgPath(empty, ""), f.ana, f.bia, models.InvitationRoleMember)
	person, company := f.Project(f.ana, f.org, "person"), f.Project(f.ana, f.org, "company")
	f.identify(person, cpf)
	f.identify(company, cnpj)
	f.Exec(`UPDATE projects SET agreement_migrated_at = NOW()`)
	f.require()
	path := api.OrgPath(f.org, "")
	hand := func(org *models.Organization) models.TransferredOrganization {
		t.Helper()
		return f.ana.Call(http.MethodPost, api.OrgPath(org, ":transfer-ownership"), api.Object{"new_owner_id": f.bia.ID}).Read[models.TransferredOrganization](http.StatusOK)
	}

	// Without projects there is nothing to answer for.
	if res := hand(empty); res.PendingTransfer != nil || res.OwnerID != f.bia.ID {
		t.Fatalf("empty: %+v", res)
	}
	if res := hand(f.org); res.PendingTransfer == nil || res.OwnerID != f.ana.ID || f.owner(person) != f.ana.ID.String() {
		t.Fatalf("it must wait: %+v", res)
	}
	f.caio.Call(http.MethodGet, path+"/transfer", nil).Problem(http.StatusNotFound, "not-found") // a stranger learns nothing
	f.caio.Call(http.MethodDelete, path+"/transfer", nil).Problem(http.StatusNotFound, "not-found")
	f.bia.Call(http.MethodDelete, path+"/transfer", nil).Problem(http.StatusForbidden, "insufficient-role")
	f.ana.Call(http.MethodDelete, path+"/transfer", nil).Is(http.StatusNoContent)

	offered := hand(f.org).PendingTransfer
	f.bia.Call(http.MethodPost, path+":leave", nil).Is(http.StatusNoContent)
	accept(f.bia, offered).Problem(http.StatusBadRequest, "not-org-member")
	f.Join(path, f.ana, f.bia, models.InvitationRoleAdmin)

	// What the last owner had offered out of the organization goes too.
	outside := f.offer(company, f.caio)
	accept(f.bia, offered).Is(http.StatusOK)
	org := f.bia.Call(http.MethodGet, path, nil).Read[models.Organization](http.StatusOK)
	if org.OwnerID != f.bia.ID || f.owner(person) != f.bia.ID.String() || f.owner(company) != f.bia.ID.String() {
		t.Errorf("not everything moved: %+v", org)
	}
	accept(f.caio, outside).Problem(http.StatusConflict, "transfer-not-pending")
	if f.Database.Count(t, `project_legal_identities WHERE tax_id_type = 'cpf'`) != 0 || f.Database.Count(t, `project_legal_identities WHERE tax_id_type = 'cnpj'`) != 1 {
		t.Error("a person's ID leaves with them, the company's stays")
	}
	if n := f.Database.Count(t, `projects WHERE organization_id = $1 AND agreement_migrated_at IS NOT NULL`, f.org.ID); n != 0 {
		t.Error("the new owner has their own agreement now")
	}
}
