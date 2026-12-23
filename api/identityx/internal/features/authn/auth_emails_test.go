package authn

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/database"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

const testHMAC = "test-hmac-secret"

// emailOps builds authn operations with the real token managers over
// per-test mockio repos, exactly like production wiring.
func emailOps(t *testing.T, ctrl *matchers.MockController, actors ports.ActorRepo, actionTokens *tokens.ActionTokenManager) *Operations {
	t.Helper()
	return New(Deps{
		Actors:        actors,
		Projects:      mock.Mock[ports.ProjectRepo](ctrl),
		PlatformRoles: mock.Mock[ports.PlatformRolesRepo](ctrl),
		Tokens:        tokens.NewManager(mock.Mock[ports.CryptoKeysRepo](ctrl), mock.Mock[ports.BlacklistRepo](ctrl), mock.Mock[ports.ActorRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl), tokens.Config{}),
		ActionTokens:  actionTokens,
		EmailSender:   mock.Mock[ports.EmailSender](ctrl),
		Tos:           newTestTosOps(t, ctrl),
		Tx:            database.NoTx{},
	})
}

// mintFor mints through the ActionTokenManager with the repo's Insert
// stubbed, and returns the token plus the anti-replay record the manager
// persisted — the exact shape tests stub GetByJTI/Consume against.
func mintFor(t *testing.T, mgr *tokens.ActionTokenManager, repo ports.ActionTokenRepo, actorID uuid.UUID, purpose models.ActionTokenPurpose) (string, models.ActionToken) {
	t.Helper()
	var rec models.ActionToken
	_ = mock.When(repo.Insert(mock.AnyContext(), mock.Any[models.ActionToken]())).
		ThenAnswer(func(args []any) []any {
			rec = args[1].(models.ActionToken)
			return []any{&rec, nil}
		})
	token, _, err := mgr.Mint(context.Background(), purpose, actorID, nil)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	return token, rec
}

// actionMgr builds an ActionTokenManager over the repo with the standard
// test TTLs.
func actionMgr(repo ports.ActionTokenRepo) *tokens.ActionTokenManager {
	return tokens.NewActionTokenManager(repo, []byte(testHMAC), tokens.ActionTokenConfig{
		VerifyTTL: 10 * time.Minute,
		ResetTTL:  10 * time.Minute,
	})
}

func TestVerifyEmailSuccess(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()
	actorID := actor.ID

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, rec := mintFor(t, mgr, repo, actorID, models.EmailVerifyActionTokenPurpose)

	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.SetVerifiedAt(mock.AnyContext(), mock.Equal(actorID), mock.Any[time.Time]())).ThenReturn(nil)

	_ = mock.When(repo.GetByJTI(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&rec, nil)
	used := rec
	now := new(time.Now())
	used.UsedAt = now
	_ = mock.When(repo.Consume(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&used, nil)

	ops := emailOps(t, ctrl, actors, mgr)
	err := ops.PostVerifyEmail(context.Background(), models.VerifyEmailInput{Token: token})
	if err != nil {
		t.Fatalf("VerifyEmail: %v", err)
	}
	_, _ = mock.Verify(repo, mock.Times(1)).Consume(mock.AnyContext(), mock.Equal(rec.JTI))
	_ = mock.Verify(actors, mock.Times(1)).SetVerifiedAt(mock.AnyContext(), mock.Equal(actorID), mock.Any[time.Time]())
}

func TestVerifyEmailIdempotentWhenAlreadyVerified(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()
	now := new(time.Now())
	actor.VerifiedAt = now

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, rec := mintFor(t, mgr, repo, actor.ID, models.EmailVerifyActionTokenPurpose)

	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)

	used := rec
	used.UsedAt = now
	_ = mock.When(repo.GetByJTI(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&used, nil)

	ops := emailOps(t, ctrl, actors, mgr)
	err := ops.PostVerifyEmail(context.Background(), models.VerifyEmailInput{Token: token})
	if err != nil {
		t.Fatalf("re-click on verified account must succeed, got %v", err)
	}
}

func TestVerifyEmailRejectsUsedTokenOnUnverifiedAccount(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor() // unverified

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, rec := mintFor(t, mgr, repo, actor.ID, models.EmailVerifyActionTokenPurpose)

	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)

	now := new(time.Now())
	used := rec
	used.UsedAt = now
	_ = mock.When(repo.GetByJTI(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&used, nil)

	ops := emailOps(t, ctrl, actors, mgr)
	err := ops.PostVerifyEmail(context.Background(), models.VerifyEmailInput{Token: token})
	if err == nil || !errors.Is(err, errs.ErrActionTokenUsed) {
		t.Fatalf("want bad request for replayed token, got %v", err)
	}
}

func TestVerifyEmailRejectsWrongPurpose(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, _ := mintFor(t, mgr, repo, actor.ID, models.PasswordResetActionTokenPurpose)

	ops := emailOps(t, ctrl, mock.Mock[ports.ActorRepo](ctrl), mgr)
	err := ops.PostVerifyEmail(context.Background(), models.VerifyEmailInput{Token: token})
	if err == nil || !errors.Is(err, errs.ErrActionTokenInvalid) {
		t.Fatalf("want bad request for reset token on verify, got %v", err)
	}
}

func TestVerifyEmailRejectsGarbageToken(t *testing.T) {
	ctrl := mock.NewMockController(t)
	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)

	ops := emailOps(t, ctrl, mock.Mock[ports.ActorRepo](ctrl), mgr)
	err := ops.PostVerifyEmail(context.Background(), models.VerifyEmailInput{Token: "not-a-jwt"})
	if err == nil || !errors.Is(err, errs.ErrActionTokenInvalid) {
		t.Fatalf("want bad request for garbage token, got %v", err)
	}
}

func TestResetPasswordSuccess(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, rec := mintFor(t, mgr, repo, actor.ID, models.PasswordResetActionTokenPurpose)

	actors := mock.Mock[ports.ActorRepo](ctrl)
	captor := mock.Captor[string]()
	_ = mock.When(actors.UpdatePasswordHash(mock.AnyContext(), mock.Equal(actor.ID), captor.Capture())).ThenReturn(nil)
	_ = mock.When(actors.GetByID(mock.AnyContext(), mock.Equal(actor.ID))).ThenReturn(&actor, nil)

	_ = mock.When(repo.GetByJTI(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&rec, nil)
	used := rec
	now := new(time.Now())
	used.UsedAt = now
	_ = mock.When(repo.Consume(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&used, nil)

	blacklist := mock.Mock[ports.BlacklistRepo](ctrl)
	ended := mock.Captor[models.BlacklistEntry]()
	_ = mock.When(blacklist.Put(mock.AnyContext(), ended.Capture())).ThenReturn(nil)

	ops := emailOps(t, ctrl, actors, mgr)
	ops.Tokens = tokens.NewManager(mock.Mock[ports.CryptoKeysRepo](ctrl), blacklist, actors, mock.Mock[ports.ProjectRepo](ctrl), tokens.Config{RefreshTTL: time.Hour})
	newPassword := "NewPassword123!"
	err := ops.PostResetPassword(context.Background(), models.ResetPasswordInput{Token: token, Password: newPassword})
	if err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	hashes := captor.Values()
	if len(hashes) != 1 {
		t.Fatalf("UpdatePasswordHash called %d times, want 1", len(hashes))
	}
	verifyErr := crypto.Verify(newPassword, hashes[0])
	if verifyErr != nil {
		t.Fatalf("stored hash does not verify against new password: %v", verifyErr)
	}
	_, _ = mock.Verify(repo, mock.Times(1)).Consume(mock.AnyContext(), mock.Equal(rec.JTI))

	// The reset ends every session the actor had.
	entries := ended.Values()
	if len(entries) != 1 || entries[0].Type != models.BlacklistEntryTypeActor || entries[0].Target != actor.ID.String() {
		t.Fatalf("want one actor entry ending the actor's sessions, got %+v", entries)
	}
}

func TestResetPasswordRejectsUsedToken(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, rec := mintFor(t, mgr, repo, actor.ID, models.PasswordResetActionTokenPurpose)

	now := new(time.Now())
	used := rec
	used.UsedAt = now
	_ = mock.When(repo.GetByJTI(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&used, nil)

	ops := emailOps(t, ctrl, mock.Mock[ports.ActorRepo](ctrl), mgr)
	err := ops.PostResetPassword(context.Background(), models.ResetPasswordInput{Token: token, Password: "NewPassword123!"})
	if err == nil || !errors.Is(err, errs.ErrActionTokenUsed) {
		t.Fatalf("want bad request for used reset token, got %v", err)
	}
}

func TestResetPasswordRejectsExpiredToken(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := testActor()

	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	mgr := actionMgr(repo)
	token, rec := mintFor(t, mgr, repo, actor.ID, models.PasswordResetActionTokenPurpose)

	// The claim is still valid, but the anti-replay record has expired —
	// the record is the authority the token module checks.
	expired := rec
	expired.ExpiresAt = time.Now().Add(-time.Hour)
	_ = mock.When(repo.GetByJTI(mock.AnyContext(), mock.Equal(rec.JTI))).ThenReturn(&expired, nil)

	ops := emailOps(t, ctrl, mock.Mock[ports.ActorRepo](ctrl), mgr)
	err := ops.PostResetPassword(context.Background(), models.ResetPasswordInput{Token: token, Password: "NewPassword123!"})
	if err == nil || !errors.Is(err, errs.ErrActionTokenExpired) {
		t.Fatalf("want bad request for expired reset token, got %v", err)
	}
}

func TestResendVerificationSilentNoOps(t *testing.T) {
	ctrl := mock.NewMockController(t)
	email := "user@example.com"

	// unknown email → 200, nothing dispatched
	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal(email), mock.Any[*uuid.UUID]())).
		ThenReturn(nil, database.ErrNotFound)
	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	ops := emailOps(t, ctrl, actors, actionMgr(repo))
	err := ops.PostResendVerification(context.Background(), models.ResendVerificationInput{Email: email})
	if err != nil {
		t.Fatalf("unknown email must be a no-op, got %v", err)
	}

	// already verified → 200, nothing dispatched
	ctrl = mock.NewMockController(t)
	actor := testActor()
	now := new(time.Now())
	actor.VerifiedAt = now
	sender := mock.Mock[ports.EmailSender](ctrl)
	actors = mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal(email), mock.Any[*uuid.UUID]())).ThenReturn(&actor, nil)
	ops = newOpsWithSender(t, ctrl, actors, sender)
	verifyErr := ops.PostResendVerification(context.Background(), models.ResendVerificationInput{Email: email})
	if verifyErr != nil {
		t.Fatalf("verified actor must be a no-op, got %v", verifyErr)
	}
	_ = mock.Verify(sender, mock.Times(0)).SendVerify(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project]())
}

func TestResendVerificationDispatches(t *testing.T) {
	ctrl := mock.NewMockController(t)
	email := "user@example.com"
	actor := new(testActor())

	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal(email), mock.Any[*uuid.UUID]())).ThenReturn(actor, nil)
	sender := mock.Mock[ports.EmailSender](ctrl)
	_ = mock.When(sender.SendVerify(mock.AnyContext(), mock.Equal(actor), mock.Any[*models.Project]())).ThenReturn(nil)

	ops := newOpsWithSender(t, ctrl, actors, sender)
	err := ops.PostResendVerification(context.Background(), models.ResendVerificationInput{Email: email})
	if err != nil {
		t.Fatalf("ResendVerification: %v", err)
	}
	_ = mock.Verify(sender, mock.Times(1)).SendVerify(mock.AnyContext(), mock.Equal(actor), mock.Any[*models.Project]())
}

func TestForgotPasswordSilentNoOps(t *testing.T) {
	ctrl := mock.NewMockController(t)
	email := "oauth@example.com"

	// OAuth-only actor (no password) → 200, nothing dispatched
	actor := new(testActor())
	sender := mock.Mock[ports.EmailSender](ctrl)
	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal(email), mock.Any[*uuid.UUID]())).ThenReturn(actor, nil)
	ops := newOpsWithSender(t, ctrl, actors, sender)
	err := ops.PostForgotPassword(context.Background(), models.ForgotPasswordInput{Email: email})
	if err != nil {
		t.Fatalf("passwordless actor must be a no-op, got %v", err)
	}
	_ = mock.Verify(sender, mock.Times(0)).SendReset(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project]())
}

func TestForgotPasswordDispatches(t *testing.T) {
	ctrl := mock.NewMockController(t)
	email := "user@example.com"
	actor := testActor()
	hash := new("some-hash")
	actor.PasswordHash = hash

	actors := mock.Mock[ports.ActorRepo](ctrl)
	_ = mock.When(actors.GetByEmail(mock.AnyContext(), mock.Equal(email), mock.Any[*uuid.UUID]())).ThenReturn(&actor, nil)
	sender := mock.Mock[ports.EmailSender](ctrl)
	_ = mock.When(sender.SendReset(mock.AnyContext(), mock.Equal(&actor), mock.Any[*models.Project]())).ThenReturn(nil)

	ops := newOpsWithSender(t, ctrl, actors, sender)
	err := ops.PostForgotPassword(context.Background(), models.ForgotPasswordInput{Email: email})
	if err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	_ = mock.Verify(sender, mock.Times(1)).SendReset(mock.AnyContext(), mock.Equal(&actor), mock.Any[*models.Project]())
}

// newOpsWithSender builds authn ops with a stubbed email sender.
func newOpsWithSender(t *testing.T, ctrl *matchers.MockController, actors ports.ActorRepo, sender ports.EmailSender) *Operations {
	t.Helper()
	repo := mock.Mock[ports.ActionTokenRepo](ctrl)
	return New(Deps{
		Actors:        actors,
		Projects:      mock.Mock[ports.ProjectRepo](ctrl),
		PlatformRoles: mock.Mock[ports.PlatformRolesRepo](ctrl),
		Tokens:        tokens.NewManager(mock.Mock[ports.CryptoKeysRepo](ctrl), mock.Mock[ports.BlacklistRepo](ctrl), mock.Mock[ports.ActorRepo](ctrl), mock.Mock[ports.ProjectRepo](ctrl), tokens.Config{}),
		ActionTokens:  actionMgr(repo),
		EmailSender:   sender,
		Tos:           newTestTosOps(t, ctrl),
		Tx:            database.NoTx{},
	})
}
