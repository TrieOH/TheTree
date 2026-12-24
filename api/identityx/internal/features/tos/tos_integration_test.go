package tos_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/emails"
	"IdentityX/internal/features/tos"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/jobs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// tosFixture is a fully wired tos Operations over a real Postgres, with an
// owner (project admin) and a plain project user.
type tosFixture struct {
	ops       *tos.Operations
	pool      *pgxpool.Pool
	repos     *sqlc.DB
	enqueued  matchers.ArgumentCaptor[jobs.Job] // the notification fan-out
	projectID uuid.UUID
	userID    uuid.UUID
	userEmail string
	ownerCtx  context.Context
	userCtx   context.Context
}

// updates are the ToS update notifications enqueued so far.
func (f *tosFixture) updates() []emails.SendTosUpdateArgs {
	out := make([]emails.SendTosUpdateArgs, 0, len(f.enqueued.Values()))
	for _, job := range f.enqueued.Values() {
		out = append(out, job.(emails.SendTosUpdateArgs))
	}
	return out
}

func setupTosFixture(t *testing.T) *tosFixture {
	t.Helper()

	w := testseed.New(t)

	ctx := context.Background()
	enqueuer := mock.Mock[emails.Enqueuer](mock.NewMockController(t))
	enqueued := mock.Captor[jobs.Job]()
	_ = mock.When(enqueuer.Enqueue(mock.AnyContext(), enqueued.Capture())).ThenReturn(nil)

	email := new("tos-owner@trieoh.com")
	owner, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("x"),
		Email:        email,
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	domain := new("https://acme.com.br")
	project, err := w.DB.CreateProject(ctx, sqlc.CreateProjectParams{
		OwnerID:     new(owner.ID),
		Name:        "Acme",
		Domain:      domain,
		DomainToken: new("tos-test-token"),
		BrandSlug:   "acmetos",
		Metadata:    json.RawMessage("{}"),
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	// Creating via the repo skips the service-level owner membership, so
	// add it explicitly — CheckProject resolves the admin through it.
	err = w.DB.AddProjectMember(ctx, sqlc.AddProjectMemberParams{
		ProjectID: project.ID,
		ActorID:   owner.ID,
		Role:      models.ProjectRoleOwner,
		Metadata:  json.RawMessage("{}"),
	})
	if err != nil {
		t.Fatalf("add owner member: %v", err)
	}
	// A plain project user (no membership row) who will accept the terms.
	userEmail := "user@acme.com.br"
	user, err := w.DB.RegisterActor(ctx, sqlc.RegisterActorParams{
		ProjectID:    &project.ID,
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("x"),
		Email:        &userEmail,
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register user: %v", err)
	}

	ownerCtx := models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: owner.ID, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
	userCtx := models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: user.ID, ProjectID: &project.ID, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})

	return &tosFixture{
		ops: tos.New(tos.Deps{
			DB:       w.DB,
			Authz:    w.Authz,
			Notifier: emails.NewTosNotifier(enqueuer, "https://idx.trieoh.com", "IdentityX"),
		}),
		pool:      w.Pool,
		repos:     w.DB,
		enqueued:  enqueued,
		projectID: project.ID,
		userID:    user.ID,
		userEmail: userEmail,
		ownerCtx:  ownerCtx,
		userCtx:   userCtx,
	}
}

// TestTosLifecycleRealDB pins the terms flow end to end against a real
// Postgres (testcontainers): the v0 → v1 migration semantics, version
// bumping, the acceptance ledger's per-version uniqueness and idempotency,
// the continued-use stamp, and the notification fan-out for every created
// or updated version.
func TestTosLifecycleRealDB(t *testing.T) {
	f := setupTosFixture(t)

	// v0: no terms, GetCurrent misses.
	_, err := f.ops.GetProjectTos(context.Background(), f.projectID)
	if err == nil {
		t.Fatal("project without terms must surface as not-found")
	}

	v1 := f.introduceV1(t)
	f.acceptV1(t, v1)
	f.updateToV2(t)
	f.stampContinuedUse(t)
	f.checkLedger(t)
	f.checkOutsider(t)
}

// introduceV1 covers the v0 → v1 migration: version 1 with a ~30-day
// notice window and one notification for the existing users.
func (f *tosFixture) introduceV1(t *testing.T) *models.TermsOfService {
	t.Helper()

	v1, err := f.ops.PostProjectTos(f.ownerCtx, f.projectID, "Termos v1 em Português")
	if err != nil {
		t.Fatalf("create v1: %v", err)
	}
	if v1.Version != 1 {
		t.Fatalf("first version must be 1, got %d", v1.Version)
	}
	if until := time.Until(v1.EffectiveAt); until < 29*24*time.Hour || until > 31*24*time.Hour {
		t.Fatalf("effective date must sit ~30 days out, got %v", until)
	}
	if len(f.updates()) != 1 || f.updates()[0].TosVersion != 1 || f.updates()[0].ProjectID == nil || *f.updates()[0].ProjectID != f.projectID {
		t.Fatalf("v1 introduction must enqueue one notification, got %+v", f.updates())
	}

	// Creating again conflicts; the admin must go through Update.
	_, err = f.ops.PostProjectTos(f.ownerCtx, f.projectID, "dup")
	if err == nil {
		t.Fatal("second Create must conflict")
	}
	return v1
}

// acceptV1 covers the explicit clickwrap path: the ledger row pins the
// version with a content hash, and re-accepting is idempotent.
func (f *tosFixture) acceptV1(t *testing.T, v1 *models.TermsOfService) {
	t.Helper()

	acc1, err := f.ops.PostTosAcceptance(f.userCtx, testseed.Caller(f.userCtx), f.projectID)
	if err != nil {
		t.Fatalf("accept v1: %v", err)
	}
	if acc1.TosVersion != v1.Version || len(acc1.ContentHash) != 64 {
		t.Fatalf("acceptance must pin version 1 and a sha256 hash, got %+v", acc1)
	}
	if acc1.Source != models.TosAcceptanceClickwrap {
		t.Fatalf("explicit acceptance must be clickwrap, got %q", acc1.Source)
	}
	_, err = f.ops.PostTosAcceptance(f.userCtx, testseed.Caller(f.userCtx), f.projectID)
	if err != nil {
		t.Fatalf("re-accept v1 must be idempotent: %v", err)
	}
}

// updateToV2 covers the version bump: v2, a fresh notice window, and a
// second notification.
func (f *tosFixture) updateToV2(t *testing.T) *models.TermsOfService {
	t.Helper()

	time.Sleep(10 * time.Millisecond)
	v2, err := f.ops.PutProjectTos(f.ownerCtx, f.projectID, "Termos v2 em Português")
	if err != nil {
		t.Fatalf("update to v2: %v", err)
	}
	if v2.Version != 2 {
		t.Fatalf("update must bump to version 2, got %d", v2.Version)
	}
	if len(f.updates()) != 2 || f.updates()[1].TosVersion != 2 {
		t.Fatalf("v2 update must enqueue one notification, got %+v", f.updates())
	}
	return v2
}

// stampContinuedUse covers the login stamp: with v2 already effective, the
// first StampUse records a continued_use row and the next one is a no-op.
func (f *tosFixture) stampContinuedUse(t *testing.T) {
	t.Helper()

	// The test pulls the effective date into the past to skip the notice
	// window (the login path delegates to StampUse).
	_, err := f.pool.Exec(context.Background(), "UPDATE terms_of_service SET effective_at = NOW() - INTERVAL '1 hour' WHERE project_id = $1", f.projectID)
	if err != nil {
		t.Fatalf("pull effective_at into the past: %v", err)
	}
	f.ops.StampUse(context.Background(), &models.Actor{ID: f.userID, ProjectID: &f.projectID})
	// Stamping again (next login) must not duplicate the row.
	f.ops.StampUse(context.Background(), &models.Actor{ID: f.userID, ProjectID: &f.projectID})
}

// checkLedger verifies the admin audit listing shows exactly one row per
// accepted version with the right consent source and the actor email.
func (f *tosFixture) checkLedger(t *testing.T) {
	t.Helper()

	listing, err := f.ops.ListTosAcceptances(f.ownerCtx, f.projectID)
	if err != nil {
		t.Fatalf("list acceptances: %v", err)
	}
	if len(listing) != 2 {
		t.Fatalf("ledger must hold one row per accepted version, got %d", len(listing))
	}
	sawClickwrap, sawContinuedUse := false, false
	for _, row := range listing {
		if row.ActorEmail == nil || *row.ActorEmail != f.userEmail {
			continue
		}
		switch {
		case row.TosVersion == 1 && row.Source == models.TosAcceptanceClickwrap:
			sawClickwrap = true
		case row.TosVersion == 2 && row.Source == models.TosAcceptanceContinuedUse:
			sawContinuedUse = true
		}
	}
	if !sawClickwrap || !sawContinuedUse {
		t.Fatalf("ledger must show clickwrap v1 and continued_use v2, got %+v", listing)
	}
}

// checkOutsider verifies a platform-level actor outside the project can
// never record an acceptance.
func (f *tosFixture) checkOutsider(t *testing.T) {
	t.Helper()

	ctx := context.Background()
	outsiderEmail := new("outsider@trieoh.com")
	outsider, err := f.repos.RegisterActor(ctx, sqlc.RegisterActorParams{
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: new("x"),
		Email:        outsiderEmail,
		Type:         models.HumanActorType,
	})
	if err != nil {
		t.Fatalf("register outsider: %v", err)
	}
	outsiderCtx := models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: outsider.ID, Type: models.HumanActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
	_, err = f.ops.PostTosAcceptance(outsiderCtx, testseed.Caller(outsiderCtx), f.projectID)
	if err == nil {
		t.Fatal("actor outside the project must not be able to accept")
	}
}

func TestSyncPlatformTosRealDB(t *testing.T) {
	f := setupTosFixture(t)
	t.Run("sync v1 is idempotent and notifies once", f.testPlatformSyncV1)
	t.Run("platform actor accepts v1 and project actor is rejected", f.testPlatformAcceptV1)
	t.Run("changed content bumps to v2 and notifies", f.testPlatformSyncV2)
}

func (f *tosFixture) testPlatformSyncV1(t *testing.T) {
	ctx := context.Background()
	err := f.ops.SyncPlatformTos(ctx)
	if err != nil {
		t.Fatalf("first SyncPlatformTos: %v", err)
	}
	err = f.ops.SyncPlatformTos(ctx)
	if err != nil {
		t.Fatalf("second SyncPlatformTos: %v", err)
	}
	gotV1, err := f.ops.GetPlatformTos(ctx)
	if err != nil || gotV1.Version != 1 || gotV1.ProjectID != nil || gotV1.Content != tos.EmbeddedPlatformTos() {
		t.Fatalf("want platform tos v1, got %+v err=%v", gotV1, err)
	}
	if len(f.updates()) != 1 || f.updates()[0].ProjectID != nil || f.updates()[0].TosVersion != 1 {
		t.Fatalf("want 1 platform tos v1 notification, got %+v", f.updates())
	}
}

func (f *tosFixture) testPlatformAcceptV1(t *testing.T) {
	acc, err := f.ops.PostPlatformTosAcceptance(f.ownerCtx, testseed.Caller(f.ownerCtx))
	if err != nil || acc.ProjectID != nil || acc.TosVersion != 1 {
		t.Fatalf("PostPlatformTosAcceptance v1: %+v err=%v", acc, err)
	}
	_, err = f.ops.PostPlatformTosAcceptance(f.userCtx, testseed.Caller(f.userCtx))
	if err == nil {
		t.Fatal("project actor must not be able to accept platform tos")
	}
}

func (f *tosFixture) testPlatformSyncV2(t *testing.T) {
	ctx := context.Background()
	err := f.ops.SyncPlatformTosWith(ctx, "<h1>Updated Platform Terms v2</h1>")
	if err != nil {
		t.Fatalf("SyncPlatformTosWith v2: %v", err)
	}
	gotV2, err := f.ops.GetPlatformTos(ctx)
	if err != nil || gotV2.Version != 2 || gotV2.ProjectID != nil {
		t.Fatalf("want platform tos v2, got %+v err=%v", gotV2, err)
	}
	if len(f.updates()) != 2 || f.updates()[1].ProjectID != nil || f.updates()[1].TosVersion != 2 {
		t.Fatalf("want 2 platform tos notifications, got %+v", f.updates())
	}
}
