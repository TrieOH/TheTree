package transfers_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/jobs"
	"IdentityX/internal/problems"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixture struct {
	pool      *pgxpool.Pool
	r         *testrepos.Repos
	legal     *legal_documents.Operations
	transfers *transfers.Operations
	projects  *projects.Operations
	orgs      *organizations.Operations
	// ana owns project and org, which bia is an admin of. caio is nobody.
	ana, bia, caio *models.Actor
	project        *models.Project
	org            *models.Organization
}

func must(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func wantErr(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	database.UseConstraints(problems.Constraints())
	f := &fixture{pool: testdb.Postgres(t, "../../../db/migrations")}
	f.r = testrepos.New(sqlc.New(f.pool))
	tx, log := database.NewPGXTxRunner(f.pool), f.r.Audit()
	az := authz.New(f.r.Organizations, f.r.Projects, f.r.PlatformRoles)
	f.legal = f.r.LegalOps(tx, log)
	f.transfers = f.r.TransferOps(tx, log, f.legal)
	f.projects = projects.New(projects.Deps{
		Projects: f.r.Projects, Orgs: f.r.Organizations, Actors: f.r.Actors, Authz: az, Audit: log, Tx: tx,
		Legal: f.legal, Transfers: f.transfers,
	})
	f.orgs = organizations.New(organizations.Deps{
		Actors: f.r.Actors, Orgs: f.r.Organizations, Profiles: f.r.Profiles, Authz: az, Audit: log, Tx: tx, Transfers: f.transfers,
	})
	f.ana, f.bia, f.caio = f.human(t, "ana@example.com"), f.human(t, "bia@example.com"), f.human(t, "caio@example.com")
	f.project = f.newProject(t, f.ana, nil, "anaproject")
	f.org = f.newOrg(t, f.ana, "anaorg")
	f.join(t, f.org, f.bia, models.OrganizationRoleAdmin)
	return f
}

func (f *fixture) human(t *testing.T, address string) *models.Actor {
	t.Helper()
	actor, err := f.r.Actors.Register(t.Context(), models.Actor{
		AuthMethod: models.PasswordAuthMethod, Email: &address, Type: models.HumanActorType, PasswordHash: new("x"),
	})
	must(t, "register", err)
	return actor
}

func (f *fixture) newProject(t *testing.T, owner *models.Actor, org *models.Organization, slug string) *models.Project {
	t.Helper()
	p := models.Project{OwnerID: owner.ID, Name: "Acme", BrandSlug: slug, Metadata: json.RawMessage(`{}`)}
	if org != nil {
		p.OrganizationID = &org.ID
	}
	created, err := f.r.Projects.Create(t.Context(), p)
	must(t, "project", err)
	if org == nil {
		must(t, "owner role", f.r.Projects.AddMember(t.Context(), models.ProjectMember{
			ProjectID: created.ID, ActorID: owner.ID, Role: models.ProjectRoleOwner, Metadata: json.RawMessage(`{}`),
		}))
	}
	return created
}

func (f *fixture) newOrg(t *testing.T, owner *models.Actor, slug string) *models.Organization {
	t.Helper()
	org, err := f.r.Organizations.Create(t.Context(), models.Organization{OwnerID: owner.ID, Name: "Org", Slug: slug})
	must(t, "org", err)
	f.join(t, org, owner, models.OrganizationRoleOwner)
	return org
}

func (f *fixture) join(t *testing.T, org *models.Organization, actor *models.Actor, role models.OrganizationRole) {
	t.Helper()
	must(t, "join", f.r.Organizations.AddMember(t.Context(), models.OrganizationMember{OrganizationID: org.ID, ActorID: actor.ID, Role: role}))
}

// require publishes the agreement and turns the switch on.
func (f *fixture) require(t *testing.T) {
	t.Helper()
	f.legal.Required = true
	_, err := f.r.Legal.Publish(t.Context(), models.LegalDocument{
		Kind: models.LegalProjectAgreement, Version: models.LegalVersion{Major: 1}, Change: models.LegalMajor,
		Summary: "First.", Content: "Text", ContentHash: "hash", EffectiveAt: time.Now().Add(-time.Hour),
	})
	must(t, "publish", err)
}

func as(actor *models.Actor) context.Context {
	return credential(actor, models.TokenCredentialType)
}

func credential(actor *models.Actor, kind models.CredentialType) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{ID: actor.ID, Type: actor.Type}, Cred: models.Credential{Type: kind},
	})
}

func (f *fixture) give(t *testing.T, project *models.Project, to *models.Actor) (*models.TransferredProject, error) {
	t.Helper()
	return f.projects.TransferProject(as(f.ana), models.TransferProjectInput{ProjectID: project.ID, TargetActorID: &to.ID})
}

func (f *fixture) offer(t *testing.T, project *models.Project, to *models.Actor) *models.OwnershipTransfer {
	t.Helper()
	res, err := f.give(t, project, to)
	must(t, "transfer", err)
	if res.PendingTransfer == nil || res.OwnerID != f.ana.ID {
		t.Fatalf("it must wait for the new owner: %+v", res)
	}
	return res.PendingTransfer
}

func (f *fixture) owner(t *testing.T, project *models.Project) uuid.UUID {
	t.Helper()
	p, err := f.r.Projects.GetByID(t.Context(), project.ID)
	must(t, "project", err)
	return p.OwnerID
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	must(t, sql, f.pool.QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := f.pool.Exec(t.Context(), sql, args...)
	must(t, sql, err)
}

func (f *fixture) identify(t *testing.T, project *models.Project, kind string) {
	t.Helper()
	f.exec(t, `INSERT INTO project_legal_identities (project_id, legal_name, tax_id_type, encrypted_tax_id) VALUES ($1, 'x', $2, 'x')`, project.ID, kind)
}

func (f *fixture) notified(t *testing.T, actor *models.Actor, kind string) []models.Notification {
	t.Helper()
	list, err := f.r.Notifications.ListForActor(t.Context(), actor.ID, false, &kind, 10, 0)
	must(t, "notifications", err)
	return list
}

const version = "1.0"

// wantFreshStart checks that what came with the old owner went with them.
func (f *fixture) wantFreshStart(t *testing.T, project *models.Project) {
	t.Helper()
	if n := f.count(t, `SELECT COUNT(*) FROM project_legal_identities`); n != 0 {
		t.Error("the new owner answers under the old one's name")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM projects WHERE id = $1 AND agreement_migrated_at IS NULL AND NOT show_on_profile`, project.ID); n != 1 {
		t.Error("the project kept the old owner's agreement or choice")
	}
}

// wantOnlyFor checks that only the new owner sees the offer and can answer.
func (f *fixture) wantOnlyFor(t *testing.T, offered *models.OwnershipTransfer, to *models.Actor) {
	t.Helper()
	mine, err := f.transfers.ListMyTransfers(as(to))
	must(t, "list", err)
	if len(mine) != 1 || mine[0].ID != offered.ID || mine[0].Name != "Acme" || time.Until(mine[0].ExpiresAt) < 6*24*time.Hour {
		t.Fatalf("theirs: %+v", mine)
	}
	if len(f.notified(t, to, models.NotificationTransferOffered)) != 1 {
		t.Error("they weren't told")
	}
	for _, other := range []*models.Actor{f.ana, f.caio} {
		list, err := f.transfers.ListMyTransfers(as(other))
		if err != nil || len(list) != 0 {
			t.Errorf("somebody else's: %v %v", list, err)
		}
		_, err = f.transfers.AcceptTransfer(as(other), offered.ID, new(version), nil)
		wantErr(t, "accept somebody else's", err, database.ErrNotFound)
		_, err = f.transfers.DeclineTransfer(as(other), offered.ID)
		wantErr(t, "decline somebody else's", err, database.ErrNotFound)
	}
}

func TestTransferWaitsForTheNewOwnerRealDB(t *testing.T) {
	f := newFixture(t)
	f.require(t)
	f.exec(t, `UPDATE projects SET agreement_migrated_at = NOW(), show_on_profile = TRUE`)
	f.identify(t, f.project, "cnpj")
	offered := f.offer(t, f.project, f.bia)

	f.wantOnlyFor(t, offered, f.bia)
	_, err := f.transfers.GetProjectTransfer(as(f.caio), f.project.ID)
	wantErr(t, "stranger", err, libauthz.ErrInsufficientRole)
	seen, err := f.transfers.GetProjectTransfer(as(f.ana), f.project.ID)
	if err != nil || seen.ID != offered.ID {
		t.Fatalf("owner's view: %+v %v", seen, err)
	}
	_, err = f.give(t, f.project, f.caio)
	wantErr(t, "a second one", err, errs.ErrTransferAlreadyPending)

	// Accepting takes the person, and a tick for this project.
	_, err = f.transfers.AcceptTransfer(credential(f.bia, models.APIKeyCredentialType), offered.ID, new(version), nil)
	wantErr(t, "by API key", err, errs.ErrHumanOnly)
	_, err = f.transfers.AcceptTransfer(as(f.bia), offered.ID, nil, nil)
	if _, ok := errors.AsType[*errs.LegalAcceptanceRequiredError](err); !ok {
		t.Fatalf("without a tick: %v", err)
	}
	if f.owner(t, f.project) != f.ana.ID {
		t.Fatal("the old owner stays until then")
	}
	accepted, err := f.transfers.AcceptTransfer(as(f.bia), offered.ID, new(version), nil)
	must(t, "accept", err)
	if accepted.Status != models.TransferAccepted || accepted.RespondedAt == nil || f.owner(t, f.project) != f.bia.ID {
		t.Fatalf("accepted: %+v", accepted)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM legal_acceptances WHERE actor_id = $1 AND source = 'ownership_transfer'`, f.bia.ID); n != 1 {
		t.Errorf("%d acceptances", n)
	}
	role, err := f.r.Projects.GetRole(t.Context(), f.ana.ID, f.project.ID)
	if err != nil || role != models.ProjectRoleAdmin {
		t.Errorf("the old owner is now %q, %v", role, err)
	}
	f.wantFreshStart(t, f.project)
	if len(f.notified(t, f.ana, models.NotificationTransferAccepted)) != 1 {
		t.Error("the old owner wasn't told")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_log WHERE action IN ('project.transfer_offered', 'project.transferred') AND target_id = $1`, f.project.ID); n != 2 {
		t.Errorf("%d audit entries", n)
	}
	_, err = f.transfers.AcceptTransfer(as(f.bia), offered.ID, new(version), nil)
	wantErr(t, "again", err, errs.ErrTransferNotPending)
}

func TestTransferDeclinedCancelledExpiredRealDB(t *testing.T) {
	f := newFixture(t)
	f.require(t)
	offered := f.offer(t, f.project, f.bia)
	declined, err := f.transfers.DeclineTransfer(as(f.bia), offered.ID)
	must(t, "decline", err)
	if declined.Status != models.TransferDeclined || len(f.notified(t, f.ana, models.NotificationTransferDeclined)) != 1 {
		t.Errorf("declined: %+v", declined)
	}

	offered = f.offer(t, f.project, f.bia)
	wantErr(t, "cancel by a stranger", f.transfers.CancelProjectTransfer(as(f.bia), f.project.ID), libauthz.ErrInsufficientRole)
	must(t, "cancel", f.transfers.CancelProjectTransfer(as(f.ana), f.project.ID))
	_, err = f.transfers.AcceptTransfer(as(f.bia), offered.ID, new(version), nil)
	wantErr(t, "accept a cancelled one", err, errs.ErrTransferNotPending)
	wantErr(t, "cancel nothing", f.transfers.CancelProjectTransfer(as(f.ana), f.project.ID), database.ErrNotFound)

	// An expired one can't be accepted, and stands in nobody's way.
	offered = f.offer(t, f.project, f.bia)
	f.exec(t, `UPDATE ownership_transfers SET expires_at = NOW() WHERE id = $1`, offered.ID)
	_, err = f.transfers.AcceptTransfer(as(f.bia), offered.ID, new(version), nil)
	wantErr(t, "accept an expired one", err, errs.ErrTransferNotPending)
	again := f.offer(t, f.project, f.caio)
	f.exec(t, `UPDATE ownership_transfers SET expires_at = NOW() WHERE id = $1`, again.ID)
	worker := jobs.NewCleanupInvitationsWorker(f.r.Invitations, f.r.Notifications, f.r.Transfers)
	must(t, "cleanup", worker.Work(t.Context(), jobs.CleanupInvitationsArgs{}))
	if n := f.count(t, `SELECT COUNT(*) FROM ownership_transfers WHERE status = 'expired'`); n != 2 {
		t.Errorf("%d expired", n)
	}
	if n := f.notified(t, f.caio, models.NotificationTransferOffered); len(n) != 1 || n[0].ReadAt == nil {
		t.Errorf("the notification of an expired transfer stays open: %+v", n)
	}
	if f.owner(t, f.project) != f.ana.ID {
		t.Error("the project moved")
	}

	// Deleting the project takes the offer with it.
	f.offer(t, f.project, f.bia)
	must(t, "delete", f.projects.DeleteProject(as(f.ana), f.project.ID))
	if n := f.count(t, `SELECT COUNT(*) FROM ownership_transfers WHERE status = 'pending'`); n != 0 {
		t.Errorf("%d still pending", n)
	}
}

// Nobody is asked while the switch is off, nothing is published, or the
// owner stays the same.
func TestImmediateTransfersRealDB(t *testing.T) {
	f := newFixture(t)
	moved, err := f.give(t, f.project, f.bia)
	must(t, "nothing published", err)
	if moved.PendingTransfer != nil || moved.OwnerID != f.bia.ID {
		t.Fatalf("moved: %+v", moved)
	}

	f.require(t)
	f.legal.Required = false
	second := f.newProject(t, f.ana, nil, "second")
	moved, err = f.give(t, second, f.bia)
	must(t, "switch off", err)
	if moved.OwnerID != f.bia.ID || len(f.notified(t, f.bia, models.NotificationLegalPublished)) != 1 {
		t.Error("moved without telling the new owner there is something to accept")
	}

	f.legal.Required = true
	third := f.newProject(t, f.ana, nil, "third")
	f.identify(t, third, "cpf")
	f.exec(t, `UPDATE projects SET agreement_migrated_at = NOW() WHERE id = $1`, third.ID)
	moved, err = f.projects.TransferProject(as(f.ana), models.TransferProjectInput{ProjectID: third.ID, TargetOrganizationID: &f.org.ID})
	must(t, "into one's own organization", err)
	if moved.PendingTransfer != nil || moved.OrganizationID == nil {
		t.Errorf("own organization: %+v", moved)
	}
	moved, err = f.give(t, third, f.ana)
	must(t, "and back", err)
	if moved.PendingTransfer != nil || moved.OrganizationID != nil {
		t.Errorf("back: %+v", moved)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM project_legal_identities i JOIN projects p ON p.id = i.project_id WHERE p.agreement_migrated_at IS NOT NULL`); n != 1 {
		t.Error("moving between one's own places changes nothing about who answers for it")
	}
}

func TestTransferToAnOrganizationRealDB(t *testing.T) {
	f := newFixture(t)
	f.require(t)
	biaOrg := f.newOrg(t, f.bia, "biaorg")
	f.join(t, biaOrg, f.ana, models.OrganizationRoleAdmin)
	start := func() *models.OwnershipTransfer {
		t.Helper()
		res, err := f.projects.TransferProject(as(f.ana), models.TransferProjectInput{ProjectID: f.project.ID, TargetOrganizationID: &biaOrg.ID})
		must(t, "transfer", err)
		if res.PendingTransfer == nil || res.PendingTransfer.ToOwnerID != f.bia.ID {
			t.Fatalf("it's the organization's owner who accepts: %+v", res)
		}
		return res.PendingTransfer
	}
	// The organization got another owner in between.
	stale := start()
	f.exec(t, `UPDATE organizations SET owner_id = $1 WHERE id = $2`, f.caio.ID, biaOrg.ID)
	_, err := f.transfers.AcceptTransfer(as(f.bia), stale.ID, new(version), nil)
	wantErr(t, "accept for an organization that isn't theirs", err, errs.ErrTransferNotPending)
	if n := f.count(t, `SELECT COUNT(*) FROM legal_acceptances`); n != 0 {
		t.Error("a transfer that fails leaves no acceptance")
	}
	f.exec(t, `UPDATE organizations SET owner_id = $1 WHERE id = $2`, f.bia.ID, biaOrg.ID)

	_, err = f.transfers.AcceptTransfer(as(f.bia), stale.ID, new(version), nil)
	must(t, "accept", err)
	p, err := f.r.Projects.GetByID(t.Context(), f.project.ID)
	must(t, "project", err)
	if p.OwnerID != f.bia.ID || p.OrganizationID == nil || *p.OrganizationID != biaOrg.ID {
		t.Errorf("moved to %+v", p)
	}
}

func TestOrganizationTransferRealDB(t *testing.T) {
	f := newFixture(t)
	f.require(t)
	hand := func(org *models.Organization) (*models.TransferredOrganization, error) {
		return f.orgs.TransferOrganizationOwnership(as(f.ana), models.TransferOrganizationOwnershipInput{OrganizationID: org.ID, NewOwnerID: f.bia.ID})
	}
	// Without projects there is nothing to answer for.
	empty := f.newOrg(t, f.ana, "emptyorg")
	f.join(t, empty, f.bia, models.OrganizationRoleMember)
	res, err := hand(empty)
	must(t, "empty", err)
	if res.PendingTransfer != nil || res.OwnerID != f.bia.ID {
		t.Fatalf("empty: %+v", res)
	}

	person, company := f.newProject(t, f.ana, f.org, "person"), f.newProject(t, f.ana, f.org, "company")
	f.identify(t, person, "cpf")
	f.identify(t, company, "cnpj")
	f.exec(t, `UPDATE projects SET agreement_migrated_at = NOW()`)
	res, err = hand(f.org)
	must(t, "with projects", err)
	if res.PendingTransfer == nil || res.OwnerID != f.ana.ID || f.owner(t, person) != f.ana.ID {
		t.Fatalf("it must wait: %+v", res)
	}
	_, err = f.transfers.GetOrganizationTransfer(as(f.caio), f.org.ID)
	wantErr(t, "a stranger learns nothing", err, database.ErrNotFound)
	wantErr(t, "cancel by a stranger", f.transfers.CancelOrganizationTransfer(as(f.caio), f.org.ID), database.ErrNotFound)
	wantErr(t, "cancel by an admin", f.transfers.CancelOrganizationTransfer(as(f.bia), f.org.ID), libauthz.ErrInsufficientRole)
	must(t, "cancel", f.transfers.CancelOrganizationTransfer(as(f.ana), f.org.ID))

	res, err = hand(f.org)
	must(t, "again", err)
	must(t, "leave", f.r.Organizations.RemoveMember(t.Context(), f.bia.ID, f.org.ID))
	_, err = f.transfers.AcceptTransfer(as(f.bia), res.PendingTransfer.ID, new(version), nil)
	wantErr(t, "after leaving", err, errs.ErrNotOrgMember)
	f.join(t, f.org, f.bia, models.OrganizationRoleAdmin)

	// What the last owner had offered out of the organization goes too.
	offered := f.offer(t, company, f.caio)
	_, err = f.transfers.AcceptTransfer(as(f.bia), res.PendingTransfer.ID, new(version), nil)
	must(t, "accept", err)
	org, err := f.r.Organizations.GetByID(t.Context(), f.org.ID)
	must(t, "org", err)
	if org.OwnerID != f.bia.ID || f.owner(t, person) != f.bia.ID || f.owner(t, company) != f.bia.ID {
		t.Errorf("not everything moved: %+v", org)
	}
	_, err = f.transfers.AcceptTransfer(as(f.caio), offered.ID, new(version), nil)
	wantErr(t, "the last owner's offer", err, errs.ErrTransferNotPending)
	if f.count(t, `SELECT COUNT(*) FROM project_legal_identities WHERE tax_id_type = 'cpf'`) != 0 ||
		f.count(t, `SELECT COUNT(*) FROM project_legal_identities WHERE tax_id_type = 'cnpj'`) != 1 {
		t.Error("a person's id leaves with them, the company's stays")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM projects WHERE organization_id = $1 AND agreement_migrated_at IS NOT NULL`, f.org.ID); n != 0 {
		t.Error("the new owner has their own agreement now")
	}
}
