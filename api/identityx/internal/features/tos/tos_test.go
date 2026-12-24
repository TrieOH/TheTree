package tos

import (
	"context"
	"errors"
	"testing"
	"time"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	libauthz "github.com/TrieOH/ts/kit/authz"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// fixture is a project with an admin and a user of its own, and the
// notifications sent about its terms.
type fixture struct {
	*testseed.World

	ops      *Operations
	project  *models.Project
	admin    context.Context
	user     *models.Actor
	notified matchers.ArgumentCaptor[*models.TermsOfService]
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w := testseed.New(t)
	project, admin := w.AProject("acme"), w.Actor("admin@acme.com.br")
	w.ProjectMember(project, admin, models.ProjectRoleAdmin)

	notifier := mock.Mock[Notifier](mock.NewMockController(t))
	notified := mock.Captor[*models.TermsOfService]()
	_ = mock.When(notifier.NotifyUpdate(mock.AnyContext(), mock.Any[*models.Project](), notified.Capture())).ThenReturn(nil)
	return &fixture{
		World: w, ops: New(Deps{DB: w.DB, Authz: w.Authz, Notifier: notifier}),
		project: project, admin: testseed.As(admin), notified: notified,
		user: w.Actor("user@acme.com.br", testseed.InProject(project.ID)),
	}
}

// terms gives the project version of its terms, in effect since (or from)
// effectiveAt.
func (f *fixture) terms(t *testing.T, version int, effectiveAt time.Time) {
	t.Helper()
	_, err := f.DB.InsertTos(context.Background(), sqlc.InsertTosParams{
		ProjectID: &f.project.ID, Version: version, Content: "termos", EffectiveAt: effectiveAt,
	})
	if err != nil {
		t.Fatalf("seed terms: %v", err)
	}
}

func (f *fixture) ledger(t *testing.T) []models.TosAcceptanceWithActor {
	t.Helper()
	rows, err := f.DB.ListTosAcceptances(context.Background(), &f.project.ID)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	return rows
}

func TestCreateIntroducesV1AndNotifies(t *testing.T) {
	f := newFixture(t)

	out, err := f.ops.PostProjectTos(f.admin, f.project.ID, "<h1>Termos v1</h1>")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if out.Version != 1 {
		t.Fatalf("first version must be 1, got %d", out.Version)
	}
	if until := time.Until(out.EffectiveAt); until < 29*24*time.Hour || until > 31*24*time.Hour {
		t.Fatalf("effective date must sit ~30 days out, got %v", until)
	}
	// The v0→v1 migration notifies the existing users exactly like an update.
	if sent := f.notified.Values(); len(sent) != 1 || sent[0].Version != 1 {
		t.Fatalf("one notification must carry the new version, got %+v", sent)
	}
}

func TestCreateRejectsWhenTermsAlreadyExist(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 1, time.Now())

	_, err := f.ops.PostProjectTos(f.admin, f.project.ID, "new content")
	if !errors.Is(err, errs.ErrTosExists) {
		t.Fatalf("creating over existing terms must conflict, got %v", err)
	}
	if sent := f.notified.Values(); len(sent) != 0 {
		t.Fatalf("a refused creation must notify nobody, got %+v", sent)
	}
}

func TestCreateRejectsEmptyContent(t *testing.T) {
	f := newFixture(t)

	_, err := f.ops.PostProjectTos(f.admin, f.project.ID, "")
	if !errors.Is(err, errs.ErrTosEmpty) {
		t.Fatalf("empty content must be rejected, got %v", err)
	}
}

func TestUpdateBumpsVersionAndNotifies(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 2, time.Now())

	out, err := f.ops.PutProjectTos(f.admin, f.project.ID, "<h1>Termos v3</h1>")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if out.Version != 3 || out.Content != "<h1>Termos v3</h1>" {
		t.Fatalf("want version 3 with the new content, got %+v", out)
	}
	if sent := f.notified.Values(); len(sent) != 1 || sent[0].Version != 3 {
		t.Fatalf("one notification must carry the bumped version, got %+v", sent)
	}
}

func TestCurrentTosNilWhenAbsent(t *testing.T) {
	f := newFixture(t)

	tos, hasTos, err := f.ops.CurrentTos(context.Background(), &f.project.ID)
	if err != nil || hasTos || tos != nil {
		t.Fatalf("v0 project must resolve to no terms, got %v, %v, %v", tos, hasTos, err)
	}
}

func TestAcceptRecordsCurrentVersionWithContentHash(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 2, time.Now())
	ctx := testseed.As(f.user)

	out, err := f.ops.PostTosAcceptance(ctx, testseed.Caller(ctx), f.project.ID)
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if out.ActorID != f.user.ID || out.ProjectID == nil || *out.ProjectID != f.project.ID {
		t.Fatal("acceptance must belong to the caller and the project")
	}
	rows := f.ledger(t)
	if len(rows) != 1 {
		t.Fatalf("got %d rows in the ledger, want 1", len(rows))
	}
	recorded := rows[0]
	if recorded.TosVersion != 2 {
		t.Fatalf("acceptance must pin the current version, got %d", recorded.TosVersion)
	}
	if recorded.Source != models.TosAcceptanceClickwrap {
		t.Fatalf("explicit acceptance must be clickwrap, got %q", recorded.Source)
	}
	if len(recorded.ContentHash) != 64 {
		t.Fatalf("acceptance must pin a sha256 content hash, got %q", recorded.ContentHash)
	}
}

func TestAcceptRejectsActorOutsideProject(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 1, time.Now())
	ctx := testseed.As(f.Actor("user@other.com.br", testseed.InProject(f.AProject("other").ID)))

	_, err := f.ops.PostTosAcceptance(ctx, testseed.Caller(ctx), f.project.ID)
	if !errors.Is(err, errs.ErrActorNotInProject) {
		t.Fatalf("actor outside the project must be rejected, got %v", err)
	}
}

func TestUpdateRequiresAdmin(t *testing.T) {
	f := newFixture(t)
	member := f.Actor("member@acme.com.br")
	f.ProjectMember(f.project, member, models.ProjectRoleMember)

	_, err := f.ops.PutProjectTos(testseed.As(member), f.project.ID, "content")
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Fatalf("non-admin update must be forbidden, got %v", err)
	}
}

func TestStampUseRecordsContinuedUseAfterEffectiveDate(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 1, time.Now().Add(-48*time.Hour))
	ctx := testseed.As(f.user)
	_, err := f.ops.PostTosAcceptance(ctx, testseed.Caller(ctx), f.project.ID)
	if err != nil {
		t.Fatalf("accept v1: %v", err)
	}
	f.Exec(`UPDATE terms_of_service SET version = 2, content = 'termos v2' WHERE project_id = $1`, f.project.ID)

	err = f.ops.stampUse(context.Background(), f.user.ID, &f.project.ID)
	if err != nil {
		t.Fatalf("stampUse: %v", err)
	}
	for _, row := range f.ledger(t) {
		if row.TosVersion != 2 {
			continue
		}
		if row.Source != models.TosAcceptanceContinuedUse {
			t.Fatalf("stamp must be continued_use, got %q", row.Source)
		}
		if len(row.ContentHash) != 64 {
			t.Fatalf("stamp must pin a sha256 content hash, got %q", row.ContentHash)
		}
		return
	}
	t.Fatal("the use of version 2 isn't in the ledger")
}

func TestStampUseSkipsInsideNoticeWindow(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 2, time.Now().Add(29*24*time.Hour))
	f.assertNoStamp(t)
}

func TestStampUseSkipsForProjectWithoutTerms(t *testing.T) {
	newFixture(t).assertNoStamp(t)
}

func (f *fixture) assertNoStamp(t *testing.T) {
	t.Helper()
	err := f.ops.stampUse(context.Background(), f.user.ID, &f.project.ID)
	if err != nil {
		t.Fatalf("stampUse: %v", err)
	}
	if rows := f.ledger(t); len(rows) != 0 {
		t.Fatalf("want no stamp, got %+v", rows)
	}
}

func TestStampUseSkipsWhenAlreadyAccepted(t *testing.T) {
	f := newFixture(t)
	f.terms(t, 2, time.Now().Add(-24*time.Hour))
	ctx := testseed.As(f.user)
	_, err := f.ops.PostTosAcceptance(ctx, testseed.Caller(ctx), f.project.ID)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}

	err = f.ops.stampUse(context.Background(), f.user.ID, &f.project.ID)
	if err != nil {
		t.Fatalf("stampUse: %v", err)
	}
	if rows := f.ledger(t); len(rows) != 1 || rows[0].Source != models.TosAcceptanceClickwrap {
		t.Fatalf("want only the explicit acceptance, got %+v", rows)
	}
}
