package authn_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/authn"
	"IdentityX/internal/features/emails"
	"IdentityX/internal/features/keys"
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/profiles"
	"IdentityX/internal/features/projects"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/ops"
	"IdentityX/models"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/backend/backendtest"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/types"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

type securityFixture struct {
	pool         *pgxpool.Pool
	db           *db.DB
	tokensMgr    *sessions.Manager
	actionTokens *sessions.ActionTokenManager
	authnOps     *authn.Operations
	projOps      *projects.Operations
	enqueued     *backendtest.Jobs
}

func newSecurityFixture(t *testing.T) *securityFixture {
	t.Helper()
	w := testsetup.New(t)

	vault, err := crypto.NewVault("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	mustNoErr(t, "NewVault", err)

	_, err = w.DB.UpsertProfileSchema(context.Background(), profiles.OrganizationSchema())
	mustNoErr(t, "organization schema", err)

	keysMgr := keys.NewManager(w.DB, keys.Config{
		KeyLifetime:    168 * time.Hour,
		RefreshTTL:     7 * 24 * time.Hour,
		RotateInterval: time.Hour,
		Vault:          vault,
	})
	mustNoErr(t, "EnsureAll", keysMgr.EnsureAll(context.Background()))

	tokensMgr := sessions.NewManager(w.DB, sessions.Config{
		Issuer:     "https://identityx.test",
		AccessTTL:  time.Hour,
		RefreshTTL: 7 * 24 * time.Hour,
		Vault:      vault,
	}, sessions.WithKeys(keysMgr))

	actionTokens := sessions.NewActionTokenManager(w.DB, []byte("test-hmac-secret-32-bytes-long!!"), sessions.ActionTokenConfig{
		VerifyTTL: time.Hour,
		ResetTTL:  time.Hour,
	})

	sender := emails.NewSender(actionTokens, "https://idx.test", "IdentityX", w.Queue)

	return &securityFixture{
		pool:         w.Pool,
		db:           w.DB,
		tokensMgr:    tokensMgr,
		actionTokens: actionTokens,
		enqueued:     w.Jobs,
		authnOps: authn.New(authn.Deps{
			DB:           w.DB,
			Tokens:       tokensMgr,
			ActionTokens: actionTokens,
			EmailSender:  sender,
			Legal: legal_documents.New(legal_documents.Deps{
				DB: w.DB, Authz: w.Authz, Queue: w.Queue, Hasher: testsetup.Hasher,
			}),
			Audit: w.Audit,
		}),
		projOps: projects.New(projects.Deps{
			Members: ops.Members(w), DB: w.DB, Keys: keysMgr, Authz: w.Authz, Audit: w.Audit, Legal: ops.Legal(w), Transfers: ops.Transfers(w, ops.Legal(w)),
		}),
	}
}

func TestChangePasswordAndLogoutAllRealDB(t *testing.T) {
	f := newSecurityFixture(t)
	ctx := context.Background()

	// Platform actor
	platformUser := seedHumanActor(t, f.db, "sec-platform@trieoh.com", nil)
	platformCtx := callerCtx(platformUser)

	// OAuth-only actor (no password set)
	oauthEmail := new("oauth-only@trieoh.com")
	oauthUser, err := f.db.RegisterActor(ctx, db.RegisterActorParams{
		AuthMethod: models.AuthMethod(models.GoogleIdentityProvider),
		Email:      oauthEmail,
		Type:       models.HumanActorType,
	})
	mustNoErr(t, "Register oauth actor", err)
	mustErrIs(t, "OAuth-only change-password", f.authnOps.PostChangePassword(callerCtx(oauthUser), testsetup.Caller(callerCtx(oauthUser)), models.ChangePasswordInput{
		CurrentPassword: "AnyPassword1!",
		NewPassword:     "NewPassword1!",
	}), errs.ErrNoPasswordSet)

	// Wrong current password rejected
	mustErrIs(t, "wrong current password", f.authnOps.PostChangePassword(platformCtx, testsetup.Caller(platformCtx), models.ChangePasswordInput{
		CurrentPassword: "WrongPassword1!",
		NewPassword:     "NewPassword1!",
	}), errs.ErrInvalidCurrentPassword)

	// Happy path: platform actor changes password and old sessions are revoked
	toksBefore, err := f.tokensMgr.Mint(ctx, platformUser)
	mustNoErr(t, "Mint before change-password", err)

	newPass := "N3wS3curePass!"
	mustNoErr(t, "PostChangePassword (platform)", f.authnOps.PostChangePassword(platformCtx, testsetup.Caller(platformCtx), models.ChangePasswordInput{
		CurrentPassword: testLGPDPassword,
		NewPassword:     types.Password(newPass),
	}))

	mustErrIs(t, "access token revoked after change-password", f.tokensMgr.Verify(ctx, toksBefore.AccessToken, &models.AccessClaims{}), errs.ErrTokenRevoked)
	mustErrIs(t, "refresh token revoked after change-password", f.tokensMgr.Verify(ctx, toksBefore.RefreshToken, &models.RefreshClaims{}), errs.ErrTokenRevoked)

	_, err = f.authnOps.PostLogin(ctx, models.IDXLoginInput{Email: types.Email(*platformUser.Email), Password: testLGPDPassword})
	mustErrIs(t, "old password login fails", err, errs.ErrInvalidCredentials)

	_, err = f.authnOps.PostLogin(ctx, models.IDXLoginInput{Email: types.Email(*platformUser.Email), Password: types.Password(newPass)})
	mustNoErr(t, "new password login succeeds", err)

	// Project actor: change-password + logout-all
	proj, err := f.projOps.CreateProject(platformCtx, testsetup.Caller(platformCtx), models.CreateProjectInput{
		Name: "Security App", BrandSlug: "secapp",
	})
	mustNoErr(t, "CreateProject", err)

	projUser := seedHumanActor(t, f.db, "sec-proj@trieoh.com", &proj.ID)
	projUserCtx := callerCtx(projUser)

	projTok1, err := f.tokensMgr.Mint(ctx, projUser)
	mustNoErr(t, "Mint device 1", err)
	projTok2, err := f.tokensMgr.Mint(ctx, projUser)
	mustNoErr(t, "Mint device 2", err)

	mustNoErr(t, "PostLogoutAll (project)", sessions.New(sessions.Deps{DB: f.db, Tokens: f.tokensMgr}).PostLogoutAll(projUserCtx, testsetup.Caller(projUserCtx)))
	mustErrIs(t, "device 1 access revoked", f.tokensMgr.Verify(ctx, projTok1.AccessToken, &models.AccessClaims{}), errs.ErrTokenRevoked)
	mustErrIs(t, "device 1 refresh revoked", f.tokensMgr.Verify(ctx, projTok1.RefreshToken, &models.RefreshClaims{}), errs.ErrTokenRevoked)
	mustErrIs(t, "device 2 access revoked", f.tokensMgr.Verify(ctx, projTok2.AccessToken, &models.AccessClaims{}), errs.ErrTokenRevoked)
	mustErrIs(t, "device 2 refresh revoked", f.tokensMgr.Verify(ctx, projTok2.RefreshToken, &models.RefreshClaims{}), errs.ErrTokenRevoked)

	// Project actor change-password
	mustNoErr(t, "PostChangePassword (project)", f.authnOps.PostChangePassword(projUserCtx, testsetup.Caller(projUserCtx), models.ChangePasswordInput{
		CurrentPassword: testLGPDPassword,
		NewPassword:     types.Password(newPass),
	}))
	_, err = f.authnOps.PostLogin(ctx, models.IDXLoginInput{Email: types.Email(*projUser.Email), Password: types.Password(newPass), ProjectID: &proj.ID})
	mustNoErr(t, "project actor login with new password", err)
}

func extractEmailChangeTokens(t *testing.T, enqueued *backendtest.Jobs) (oldJob, newJob models.EmailChangeEmail) {
	t.Helper()
	sent := backendtest.Args[models.EmailChangeEmail](t, enqueued.Take(), "email_change.send")
	if len(sent) != 2 {
		t.Fatalf("expected 2 enqueued email_change jobs, got %d", len(sent))
	}
	for _, args := range sent {
		switch args.Target {
		case models.EmailChangeTargetOld:
			oldJob = args
		case models.EmailChangeTargetNew:
			newJob = args
		default:
			t.Fatalf("unexpected target: %s", args.Target)
		}
	}
	return oldJob, newJob
}

func TestChangeEmailDualConfirmationRealDB(t *testing.T) {
	f := newSecurityFixture(t)
	ctx := context.Background()

	alice := seedHumanActor(t, f.db, "alice-old@trieoh.com", nil)
	aliceCtx := callerCtx(alice)
	bob := seedHumanActor(t, f.db, "bob-taken@trieoh.com", nil)

	// Reject same email
	mustErrIs(t, "same email", f.authnOps.PostChangeEmail(aliceCtx, testsetup.Caller(aliceCtx), models.ChangeEmailInput{NewEmail: "ALICE-OLD@trieoh.com"}), errs.ErrSameEmail)

	// A taken address is accepted at request time (no enumeration) but
	// refused at completion; the account email stays put.
	mustNoErr(t, "taken email request", f.authnOps.PostChangeEmail(aliceCtx, testsetup.Caller(aliceCtx), models.ChangeEmailInput{NewEmail: types.Email(*bob.Email)}))
	takenOld, takenNew := extractEmailChangeTokens(t, f.enqueued)
	_, err := f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: takenOld.Token})
	mustNoErr(t, "confirm old (taken)", err)
	_, err = f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: takenOld.Token})
	mustErrIs(t, "replay confirmed side", err, errs.ErrInvalidEmailChangeToken)
	_, err = f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: takenNew.Token})
	mustErrIs(t, "complete into taken email", err, errs.ErrEmailTakenForScope)
	reloaded, err := f.db.GetActorByID(ctx, alice.ID)
	mustNoErr(t, "GetByID after taken attempt", err)
	if *reloaded.Email != "alice-old@trieoh.com" {
		t.Fatalf("email changed into a taken address: %s", *reloaded.Email)
	}

	// Start email change (platform actor)
	aliceTok, err := f.tokensMgr.Mint(ctx, alice)
	mustNoErr(t, "Mint alice", err)

	mustNoErr(t, "PostChangeEmail (platform)", f.authnOps.PostChangeEmail(aliceCtx, testsetup.Caller(aliceCtx), models.ChangeEmailInput{NewEmail: "alice-new@trieoh.com"}))
	oldJob, newJob := extractEmailChangeTokens(t, f.enqueued)

	// The job renders and sends both emails cleanly
	mailClient := mock.Mock[email.Sender](mock.NewMockController(t))
	var sent []email.Message
	_ = mock.When(mailClient.Send(mock.AnyContext(), mock.Any[email.Message]())).ThenAnswer(func(args []any) []any {
		sent = append(sent, args[1].(email.Message))
		return []any{nil}
	})
	mailer := emails.New(emails.Deps{DB: f.db, Email: mailClient})
	mustNoErr(t, "send to the old address", mailer.SendEmailChange(ctx, oldJob))
	mustNoErr(t, "send to the new address", mailer.SendEmailChange(ctx, newJob))
	if len(sent) != 2 {
		t.Fatalf("expected 2 emails sent, got %d", len(sent))
	}
	if !strings.Contains(sent[0].Body, "https://idx.test/confirm-email-change?token=") {
		t.Fatalf("old email body missing expected platform confirmation link")
	}

	// Step 1: confirm OLD token only -> email must NOT swap yet
	res1, err := f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: oldJob.Token})
	mustNoErr(t, "confirm old token", err)
	if res1.Completed || !res1.OldConfirmed || res1.NewConfirmed {
		t.Fatalf("after old confirm: got %+v", res1)
	}
	reloaded, err = f.db.GetActorByID(ctx, alice.ID)
	mustNoErr(t, "GetByID after partial confirm", err)
	if *reloaded.Email != "alice-old@trieoh.com" {
		t.Fatalf("email swapped prematurely: got %s", *reloaded.Email)
	}

	// Step 2: confirm NEW token -> email swaps atomically & sessions revoked
	res2, err := f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: newJob.Token})
	mustNoErr(t, "confirm new token", err)
	if !res2.Completed || !res2.OldConfirmed || !res2.NewConfirmed {
		t.Fatalf("after both confirm: got %+v", res2)
	}
	reloaded, err = f.db.GetActorByID(ctx, alice.ID)
	mustNoErr(t, "GetByID after completion", err)
	if *reloaded.Email != "alice-new@trieoh.com" {
		t.Fatalf("email not updated: got %s", *reloaded.Email)
	}
	mustErrIs(t, "old token revoked after email change", f.tokensMgr.Verify(ctx, aliceTok.AccessToken, &models.AccessClaims{}), errs.ErrTokenRevoked)

	// Replay of either token is rejected
	_, err = f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: oldJob.Token})
	mustErrIs(t, "replay old token", err, errs.ErrEmailChangeAlreadyCompleted)
	_, err = f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: newJob.Token})
	mustErrIs(t, "replay new token", err, errs.ErrEmailChangeAlreadyCompleted)
}

func TestChangeEmailDualConfirmationProjectAndExpiryRealDB(t *testing.T) {
	f := newSecurityFixture(t)
	ctx := context.Background()

	alice := seedHumanActor(t, f.db, "alice-proj-owner@trieoh.com", nil)
	aliceCtx := callerCtx(alice)

	// Project actor: reverse order (NEW first, OLD second) + project domain URL
	proj, err := f.projOps.CreateProject(aliceCtx, testsetup.Caller(aliceCtx), models.CreateProjectInput{
		Name: "Email Change App", BrandSlug: "emailapp",
	})
	mustNoErr(t, "CreateProject", err)
	_, err = f.pool.Exec(ctx, `UPDATE projects SET domain = 'tenant.example.com', domain_token = 'test-token', domain_verified_at = NOW() WHERE id = $1`, proj.ID)
	mustNoErr(t, "set project domain", err)

	projUser := seedHumanActor(t, f.db, "proj-old@trieoh.com", &proj.ID)
	projUserCtx := callerCtx(projUser)

	// Initiating a second request replaces the first one cleanly
	mustNoErr(t, "first project change-email", f.authnOps.PostChangeEmail(projUserCtx, testsetup.Caller(projUserCtx), models.ChangeEmailInput{NewEmail: "proj-temp@trieoh.com"}))
	staleOld, _ := extractEmailChangeTokens(t, f.enqueued)

	mustNoErr(t, "second project change-email", f.authnOps.PostChangeEmail(projUserCtx, testsetup.Caller(projUserCtx), models.ChangeEmailInput{NewEmail: "proj-final@trieoh.com"}))
	pOldJob, pNewJob := extractEmailChangeTokens(t, f.enqueued)
	if pOldJob.BaseDomain != "https://tenant.example.com" || pNewJob.BaseDomain != "https://tenant.example.com" {
		t.Fatalf("project baseDomain mismatch: old=%q new=%q", pOldJob.BaseDomain, pNewJob.BaseDomain)
	}
	_, err = f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: staleOld.Token})
	mustErrIs(t, "replaced request token invalidated", err, errs.ErrInvalidEmailChangeToken)

	// Confirm NEW first -> not completed yet
	pRes1, err := f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: pNewJob.Token})
	mustNoErr(t, "confirm new first", err)
	if pRes1.Completed || pRes1.OldConfirmed || !pRes1.NewConfirmed {
		t.Fatalf("after new confirm: got %+v", pRes1)
	}
	reloadedProj, err := f.db.GetActorByID(ctx, projUser.ID)
	mustNoErr(t, "GetByID project user before old confirm", err)
	if *reloadedProj.Email != "proj-old@trieoh.com" {
		t.Fatalf("project user email swapped prematurely: %s", *reloadedProj.Email)
	}

	// Confirm OLD second -> completed!
	pRes2, err := f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: pOldJob.Token})
	mustNoErr(t, "confirm old second", err)
	if !pRes2.Completed || !pRes2.OldConfirmed || !pRes2.NewConfirmed {
		t.Fatalf("after both confirm (reverse): got %+v", pRes2)
	}
	reloadedProj, err = f.db.GetActorByID(ctx, projUser.ID)
	mustNoErr(t, "GetByID project user after completion", err)
	if *reloadedProj.Email != "proj-final@trieoh.com" {
		t.Fatalf("project user email not updated: %s", *reloadedProj.Email)
	}

	// Expired token -> 410 ErrEmailChangeExpired, then cleaned up by the daily job
	mustNoErr(t, "change-email for expiry test", f.authnOps.PostChangeEmail(aliceCtx, testsetup.Caller(aliceCtx), models.ChangeEmailInput{NewEmail: "alice-exp@trieoh.com"}))
	expOld, _ := extractEmailChangeTokens(t, f.enqueued)
	_, err = f.pool.Exec(ctx, `UPDATE email_change_requests SET expires_at = NOW() - INTERVAL '1 minute' WHERE actor_id = $1 AND completed_at IS NULL`, alice.ID)
	mustNoErr(t, "backdate expires_at", err)

	_, err = f.authnOps.PostConfirmEmailChange(ctx, models.ConfirmEmailChangeInput{Token: expOld.Token})
	mustErrIs(t, "expired token", err, errs.ErrEmailChangeExpired)

	mustNoErr(t, "cleanup", f.authnOps.ForgetExpired(ctx))

	var remaining int
	mustNoErr(t, "count expired requests", f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM email_change_requests WHERE actor_id = $1 AND completed_at IS NULL`, alice.ID).Scan(&remaining))
	if remaining != 0 {
		t.Fatalf("expected 0 expired incomplete requests after cleanup, got %d", remaining)
	}
}
