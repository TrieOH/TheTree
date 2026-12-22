package authn_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/authz"
	"IdentityX/internal/features/actors"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/organizations"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/jobs"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testrepos"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testLGPDPassword = "S3curePassw0rd!"

type lgpdFixture struct {
	pool      *pgxpool.Pool
	tx        database.TxRunner
	q         *sqlc.Queries
	r         *testrepos.Repos
	tokensMgr *tokens.Manager
	authnOps  *authn.Operations
	actorsOps *actors.Operations
	orgOps    *organizations.Operations
	projOps   *projects.Operations
}

func newLGPDFixture(t *testing.T) *lgpdFixture {
	t.Helper()
	pool := testdb.Postgres(t, "../../../db/migrations")
	tx := database.NewPGXTxRunner(pool)
	q := sqlc.New(pool)
	r := testrepos.New(q)

	vault, err := crypto.NewVault("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	authzSvc := authz.New(r.Organizations, r.Projects, r.PlatformRoles)
	profileOps := profiles.New(profiles.Deps{
		Profiles: r.Profiles, Schemas: r.ProfileSchemas, Actors: r.Actors, Authz: authzSvc,
	})
	err = profileOps.SyncOrganizationSchema(context.Background())
	if err != nil {
		t.Fatalf("SyncOrganizationSchema: %v", err)
	}

	keysMgr := keys.NewManager(r.CryptoKeys, r.Projects, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     7 * 24 * time.Hour,
		RotateInterval: time.Hour,
		Vault:          vault,
	}, keys.WithTx(tx))
	err = keysMgr.EnsureAll(context.Background())
	if err != nil {
		t.Fatalf("EnsureAll: %v", err)
	}

	tokensMgr := tokens.NewManager(r.CryptoKeys, r.Blacklist, r.Actors, r.Projects, tokens.Config{
		Issuer:     "https://identityx.test",
		AccessTTL:  time.Hour,
		RefreshTTL: 7 * 24 * time.Hour,
		Vault:      vault,
	}, tokens.WithTx(tx), tokens.WithKeys(keysMgr))

	return &lgpdFixture{
		pool:      pool,
		tx:        tx,
		q:         q,
		r:         r,
		tokensMgr: tokensMgr,
		authnOps: authn.New(authn.Deps{
			Actors:        r.Actors,
			Projects:      r.Projects,
			Orgs:          r.Organizations,
			PlatformRoles: r.PlatformRoles,
			Tokens:        tokensMgr,
			Audit:         r.Audit(),
			Tx:            tx,
		}),
		actorsOps: actors.New(actors.Deps{
			Actors:   r.Actors,
			Export:   r.Actors,
			AuditLog: r.AuditLog,
			Profiles: r.Profiles,
			Projects: r.Projects,
			Authz:    authzSvc,
		}),
		orgOps: organizations.New(organizations.Deps{
			Transfers: r.TransferOps(tx, r.Audit(), r.LegalOps(tx, r.Audit())),
			Actors:    r.Actors, Orgs: r.Organizations, Profiles: r.Profiles,
			Schemas: r.ProfileSchemas, Authz: authzSvc, Audit: r.Audit(), Tx: tx,
		}),
		projOps: projects.New(projects.Deps{
			Legal: r.LegalOps(tx, r.Audit()), Directory: r.Projects, Transfers: r.TransferOps(tx, r.Audit(), r.LegalOps(tx, r.Audit())),
			Projects: r.Projects, Orgs: r.Organizations, Actors: r.Actors,
			Keys: keysMgr, Authz: authzSvc, Audit: r.Audit(), Tx: tx,
		}),
	}
}

func seedHumanActor(t *testing.T, r *testrepos.Repos, email string, projectID *uuid.UUID) *models.Actor {
	t.Helper()
	hash, err := crypto.Hash(testLGPDPassword, crypto.Default)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	now := time.Now()
	actor, err := r.Actors.Register(context.Background(), models.Actor{
		ProjectID:    projectID,
		AuthMethod:   models.PasswordAuthMethod,
		PasswordHash: &hash,
		Email:        &email,
		Type:         models.HumanActorType,
		VerifiedAt:   &now,
	})
	if err != nil {
		t.Fatalf("Register(%s): %v", email, err)
	}
	return actor
}

func callerCtx(actor *models.Actor) context.Context {
	return models.WithIdentity(context.Background(), &models.Identity{
		Sub: models.Subject{
			ID:        actor.ID,
			ProjectID: actor.ProjectID,
			Email:     actor.Email,
			Type:      actor.Type,
		},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
}

func mustNoErr(t *testing.T, label string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

func mustErrIs(t *testing.T, label string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("%s: got %v, want %v", label, got, want)
	}
}

func assertDeactivatedHidden(t *testing.T, f *lgpdFixture, ownerID, personalProjID uuid.UUID, handle, accessToken string) {
	t.Helper()
	ctx := context.Background()

	mustErrIs(t, "Verify after deactivate", f.tokensMgr.Verify(ctx, accessToken, &models.AccessClaims{}), errs.ErrTokenRevoked)

	_, err := f.r.Profiles.GetByHandle(ctx, handle, nil, models.ProfileCaller{})
	mustErrIs(t, "GetByHandle while deactivated", err, errs.ErrProfileNotFound)

	_, err = f.r.Profiles.GetPlatform(ctx, ownerID, models.ProfileCaller{})
	mustErrIs(t, "GetPlatform while deactivated", err, errs.ErrProfileNotFound)

	batch, err := f.r.Profiles.ListPlatformByActorIDs(ctx, []uuid.UUID{ownerID}, models.ProfileCaller{})
	mustNoErr(t, "ListPlatformByActorIDs", err)
	if len(batch) != 0 {
		t.Fatalf("ListPlatformByActorIDs while deactivated: len=%d, want 0", len(batch))
	}

	_, err = f.r.Projects.GetByID(ctx, personalProjID)
	mustErrIs(t, "GetByID paused personal project", err, errs.ErrProjectNotFound)

	owned, err := f.r.Projects.ListOwned(ctx, ownerID)
	mustNoErr(t, "ListOwned", err)
	if len(owned) != 0 {
		t.Fatalf("ListOwned while paused: len=%d, want 0", len(owned))
	}
}

func assertPurgedState(t *testing.T, f *lgpdFixture, ownerID, personalProjID, orgID, bobID uuid.UUID, handle string) {
	t.Helper()
	ctx := context.Background()

	_, err := f.r.Actors.GetByID(ctx, ownerID)
	mustErrIs(t, "alice permanently deleted", err, errs.ErrActorNotFound)

	var projCount int
	mustNoErr(t, "check deleted personal project", f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM projects WHERE id = $1`, personalProjID).Scan(&projCount))
	if projCount != 0 {
		t.Fatalf("paused personal project should be deleted on purge, count=%d", projCount)
	}

	var orgOwnerID *uuid.UUID
	mustNoErr(t, "check soft-deleted org", f.pool.QueryRow(ctx, `SELECT owner_id FROM organizations WHERE id = $1`, orgID).Scan(&orgOwnerID))
	if orgOwnerID != nil {
		t.Fatalf("soft-deleted org owner_id should be NULL after purge, got %v", *orgOwnerID)
	}

	exists, err := f.r.Profiles.HandleExists(ctx, handle)
	mustNoErr(t, "HandleExists", err)
	if exists {
		t.Fatalf("alice's handle should be freed after purge")
	}

	_, err = f.r.Actors.GetByID(ctx, bobID)
	mustNoErr(t, "bob deactivated 10 days ago must not be purged", err)
}

func TestAccountDeactivationReactivationAndPurgeRealDB(t *testing.T) {
	f := newLGPDFixture(t)
	ctx := context.Background()

	owner := seedHumanActor(t, f.r, "alice-lgpd@trieoh.com", nil)
	ownerCtx := callerCtx(owner)

	handle := "alice-lgpd"
	_, err := f.r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: owner.ID, Handle: &handle, Visibility: models.ProfileVisibilityPublic,
		Profile: json.RawMessage(`{"bio":"hi"}`), SchemaVersion: 1,
	})
	mustNoErr(t, "upsert profile", err)

	org, err := f.orgOps.CreateOrganization(ownerCtx, models.CreateOrganizationInput{
		Name: "Alice Org", Slug: "alice-org-lgpd",
	})
	mustNoErr(t, "CreateOrganization", err)

	mustErrIs(t, "deactivation with active org", f.authnOps.PostDeactivate(ownerCtx, nil), errs.ErrActorOwnsActiveOrganizations)
	mustNoErr(t, "DeleteOrganization", f.orgOps.DeleteOrganization(ownerCtx, org.ID))

	personalProj, err := f.projOps.CreateProject(ownerCtx, models.CreateProjectInput{
		Name: "Alice Personal App", BrandSlug: "aliceapp",
	})
	mustNoErr(t, "CreateProject", err)

	toks, err := f.tokensMgr.Mint(ctx, owner)
	mustNoErr(t, "Mint", err)

	wrong := []string{"Wrong Name"}
	mustErrIs(t, "wrong project names", f.authnOps.PostDeactivate(ownerCtx, &wrong), errs.ErrProjectNamesConfirmationMismatch)

	exact := []string{"Alice Personal App"}
	mustNoErr(t, "PostDeactivate", f.authnOps.PostDeactivate(ownerCtx, &exact))
	assertDeactivatedHidden(t, f, owner.ID, personalProj.ID, handle, toks.AccessToken)

	// Password login within 30 days reactivates actor and restores paused personal project.
	_, err = f.authnOps.PostLogin(ctx, models.IDXLoginInput{Email: *owner.Email, Password: testLGPDPassword})
	mustNoErr(t, "PostLogin within grace window", err)

	reloaded, err := f.r.Actors.GetByID(ctx, owner.ID)
	mustNoErr(t, "GetByID after reactivation", err)
	if reloaded.DeactivatedAt != nil {
		t.Fatalf("actor should be reactivated, deactivated_at=%v", reloaded.DeactivatedAt)
	}
	_, err = f.r.Projects.GetByID(ctx, personalProj.ID)
	mustNoErr(t, "personal project restored", err)
	_, err = f.r.Profiles.GetByHandle(ctx, handle, nil, models.ProfileCaller{})
	mustNoErr(t, "profile visible after reactivation", err)

	// Deactivate again and backdate deactivated_at to 31 days ago.
	mustNoErr(t, "second PostDeactivate", f.authnOps.PostDeactivate(ownerCtx, &exact))
	_, err = f.pool.Exec(ctx, `UPDATE actors SET deactivated_at = NOW() - INTERVAL '31 days' WHERE id = $1`, owner.ID)
	mustNoErr(t, "backdate deactivated_at", err)

	_, err = f.authnOps.PostLogin(ctx, models.IDXLoginInput{Email: *owner.Email, Password: testLGPDPassword})
	mustErrIs(t, "PostLogin past 30 days", err, errs.ErrInvalidCredentials)

	stillDeactivated, err := f.r.Actors.GetByID(ctx, owner.ID)
	mustNoErr(t, "GetByID past grace", err)
	if stillDeactivated.DeactivatedAt == nil {
		t.Fatal("actor past 30 days must NOT be reactivated")
	}

	bob := seedHumanActor(t, f.r, "bob-recent@trieoh.com", nil)
	mustNoErr(t, "deactivate bob", f.r.Actors.Deactivate(ctx, bob.ID))
	_, err = f.pool.Exec(ctx, `UPDATE actors SET deactivated_at = NOW() - INTERVAL '10 days' WHERE id = $1`, bob.ID)
	mustNoErr(t, "backdate bob", err)

	worker := jobs.NewPurgeDeactivatedActorsWorker(f.q, f.tx, f.r.Audit(), testrepos.Hasher())
	mustNoErr(t, "PurgeDeactivatedActorsWorker.Work", worker.Work(ctx, jobs.PurgeDeactivatedActorsArgs{}))
	assertPurgedState(t, f, owner.ID, personalProj.ID, org.ID, bob.ID, handle)
}

func assertNoSensitiveFieldsInExport(t *testing.T, exp *models.AccountDataExport, forbiddenValues ...string) {
	t.Helper()
	raw, err := json.Marshal(exp)
	mustNoErr(t, "marshal export", err)
	rawStr := string(raw)
	for _, s := range append([]string{"password_hash", "encrypted_access_token", "encrypted_refresh_token"}, forbiddenValues...) {
		if strings.Contains(rawStr, s) {
			t.Fatalf("export JSON must NEVER contain %q", s)
		}
	}
}

func TestPlatformActorLGPDDataExportRealDB(t *testing.T) {
	f := newLGPDFixture(t)
	ctx := context.Background()

	platformUser := seedHumanActor(t, f.r, "export-platform@trieoh.com", nil)
	platformCtx := callerCtx(platformUser)

	pHandle := "export-platform"
	_, err := f.r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: platformUser.ID, Handle: &pHandle, Visibility: models.ProfileVisibilityPublic,
		Profile: json.RawMessage(`{"name":"Platform User"}`), SchemaVersion: 1,
	})
	mustNoErr(t, "upsert platform profile", err)

	org, err := f.orgOps.CreateOrganization(platformCtx, models.CreateOrganizationInput{
		Name: "Export Org", Slug: "export-org",
	})
	mustNoErr(t, "CreateOrganization", err)

	proj, err := f.projOps.CreateProject(platformCtx, models.CreateProjectInput{
		Name: "Export Project", BrandSlug: "exportproj",
	})
	mustNoErr(t, "CreateProject", err)

	secretAccess := "SUPER_SECRET_ACCESS_TOKEN"
	secretRefresh := "SUPER_SECRET_REFRESH_TOKEN"
	_, err = f.r.ExternalIdentities.Create(ctx, models.ActorExternalIdentities{
		ActorID:               platformUser.ID,
		Provider:              models.GoogleIdentityProvider,
		Subject:               "google-sub-export",
		Email:                 platformUser.Email,
		EncryptedAccessToken:  &secretAccess,
		EncryptedRefreshToken: &secretRefresh,
	})
	mustNoErr(t, "CreateExternalIdentity", err)

	_, err = f.r.Notifications.Create(ctx, models.Notification{
		ActorID:  platformUser.ID,
		Kind:     "welcome",
		Category: models.NotificationCategoryInfo,
		Payload:  json.RawMessage(`{"msg":"hello"}`),
	})
	mustNoErr(t, "CreateNotification", err)

	exp, err := f.actorsOps.GetMyDataExport(platformCtx)
	mustNoErr(t, "GetMyDataExport (platform)", err)
	assertNoSensitiveFieldsInExport(t, exp, secretAccess, secretRefresh)

	if exp.Actor.ID != platformUser.ID || exp.Profile == nil || *exp.Profile.Handle != pHandle {
		t.Fatalf("unexpected actor/profile in export: %+v", exp)
	}
	if len(exp.ExternalIdentities) != 1 || exp.ExternalIdentities[0].Provider != models.GoogleIdentityProvider {
		t.Fatalf("expected 1 external identity, got %+v", exp.ExternalIdentities)
	}
	if len(exp.Organizations) != 1 || exp.Organizations[0].OrganizationID != org.ID {
		t.Fatalf("expected 1 organization, got %+v", exp.Organizations)
	}
	if len(exp.Projects) != 1 || exp.Projects[0].ProjectID != proj.ID {
		t.Fatalf("expected 1 project, got %+v", exp.Projects)
	}
	if len(exp.Notifications) != 1 || exp.Notifications[0].Kind != "welcome" {
		t.Fatalf("expected 1 notification, got %+v", exp.Notifications)
	}
}

func TestProjectActorDeactivationAndLGPDDataExportRealDB(t *testing.T) {
	f := newLGPDFixture(t)
	ctx := context.Background()

	owner := seedHumanActor(t, f.r, "proj-owner-lgpd@trieoh.com", nil)
	proj, err := f.projOps.CreateProject(callerCtx(owner), models.CreateProjectInput{
		Name: "Tenant App", BrandSlug: "tenantapp",
	})
	mustNoErr(t, "CreateProject", err)

	projUser := seedHumanActor(t, f.r, "proj-user@trieoh.com", &proj.ID)
	projUserCtx := callerCtx(projUser)
	puHandle := "proj-user-lgpd"
	_, err = f.r.Profiles.Upsert(ctx, models.ActorProfile{
		ActorID: projUser.ID, Handle: &puHandle, Visibility: models.ProfileVisibilityPublic,
		Profile: json.RawMessage(`{"nick":"pu"}`), SchemaVersion: 1,
	})
	mustNoErr(t, "upsert project user profile", err)

	terms, err := f.r.Legal.Publish(ctx, models.LegalDocument{
		ProjectID: &proj.ID, Kind: models.LegalTerms, Version: models.LegalVersion{Major: 1}, Change: models.LegalMajor,
		Summary: "First version.", Content: "Terms", ContentHash: "abc", EffectiveAt: time.Now(),
	})
	mustNoErr(t, "Publish", err)
	_, err = f.r.Legal.RecordAcceptance(ctx, models.NewLegalAcceptance{
		ActorID: projUser.ID, DocumentID: terms.ID, ContentHash: terms.ContentHash, Source: models.LegalAcceptedAtSignUp,
	})
	mustNoErr(t, "RecordAcceptance", err)

	projExp, err := f.actorsOps.GetMyDataExport(projUserCtx)
	mustNoErr(t, "GetMyDataExport (project)", err)
	assertNoSensitiveFieldsInExport(t, projExp)

	if projExp.Actor.ProjectID == nil || *projExp.Actor.ProjectID != proj.ID {
		t.Fatalf("expected project_id %s, got %v", proj.ID, projExp.Actor.ProjectID)
	}
	if len(projExp.Organizations) != 0 || len(projExp.Projects) != 0 {
		t.Fatalf("project actor export must have empty orgs/projects, got orgs=%d projects=%d", len(projExp.Organizations), len(projExp.Projects))
	}
	if len(projExp.LegalAcceptances) != 1 {
		t.Fatalf("expected 1 acceptance, got %+v", projExp.LegalAcceptances)
	}
	got := projExp.LegalAcceptances[0]
	if got.Kind != models.LegalTerms || got.Version.String() != "1.0" || got.ContentHash != "abc" ||
		got.Source != models.LegalAcceptedAtSignUp || got.AcceptedAt.IsZero() {
		t.Fatalf("the export must say which version, its hash, how and when: %+v", got)
	}

	svcCtx := models.WithIdentity(ctx, &models.Identity{
		Sub:  models.Subject{ID: uuid.New(), ProjectID: &proj.ID, Type: models.ServiceActorType},
		Cred: models.Credential{Type: models.TokenCredentialType},
	})
	_, err = f.actorsOps.GetMyDataExport(svcCtx)
	mustErrIs(t, "service actor export", err, errs.ErrHumanOnly)

	projToks, err := f.tokensMgr.Mint(ctx, projUser)
	mustNoErr(t, "Mint project user", err)

	mustNoErr(t, "project actor PostDeactivate", f.authnOps.PostDeactivate(projUserCtx, nil))
	mustErrIs(t, "project actor token after deactivate", f.tokensMgr.Verify(ctx, projToks.AccessToken, &models.AccessClaims{}), errs.ErrTokenRevoked)

	_, err = f.r.Profiles.GetProject(ctx, proj.ID, projUser.ID, models.ProfileCaller{})
	mustErrIs(t, "GetProject while deactivated", err, errs.ErrProfileNotFound)

	_, err = f.r.Profiles.GetByHandle(ctx, puHandle, nil, models.ProfileCaller{})
	mustErrIs(t, "GetByHandle (project user) while deactivated", err, errs.ErrProfileNotFound)
}
