package authn

import (
	"context"
	"errors"
	"testing"

	"github.com/TrieOH/ts/kit/values"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

const newPassword = "NewPassword123!"

func (f *fixture) verifyEmail(token string) error {
	return f.ops.PostVerifyEmail(context.Background(), models.VerifyEmailInput{Token: token})
}

func (f *fixture) resetPassword(token string) error {
	return f.ops.PostResetPassword(context.Background(), models.ResetPasswordInput{Token: token, Password: newPassword})
}

func TestVerifyEmailSuccess(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com")
	token := f.mint(t, actor, models.EmailVerifyActionTokenPurpose)

	err := f.verifyEmail(token)
	if err != nil {
		t.Fatalf("VerifyEmail: %v", err)
	}
	if f.Reload(actor).VerifiedAt == nil {
		t.Fatal("the actor isn't verified")
	}
	if used := testseed.Read[int](f.World, `SELECT count(*) FROM action_tokens WHERE used_at IS NOT NULL`); used != 1 {
		t.Fatalf("%d tokens are used, want 1", used)
	}
}

func TestVerifyEmailIdempotentWhenAlreadyVerified(t *testing.T) {
	f := newFixture(t)
	token := f.mint(t, f.Actor("actor@trieoh.com"), models.EmailVerifyActionTokenPurpose)

	for range 2 {
		err := f.verifyEmail(token)
		if err != nil {
			t.Fatalf("re-click on verified account must succeed, got %v", err)
		}
	}
}

func TestVerifyEmailRejectsUsedTokenOnUnverifiedAccount(t *testing.T) {
	f := newFixture(t)
	token := f.mint(t, f.Actor("actor@trieoh.com"), models.EmailVerifyActionTokenPurpose)
	f.Exec(`UPDATE action_tokens SET used_at = NOW()`)

	err := f.verifyEmail(token)
	if !errors.Is(err, errs.ErrActionTokenUsed) {
		t.Fatalf("want bad request for replayed token, got %v", err)
	}
}

func TestVerifyEmailRejectsWrongPurpose(t *testing.T) {
	f := newFixture(t)
	token := f.mint(t, f.Actor("actor@trieoh.com"), models.PasswordResetActionTokenPurpose)

	err := f.verifyEmail(token)
	if !errors.Is(err, errs.ErrActionTokenInvalid) {
		t.Fatalf("want bad request for reset token on verify, got %v", err)
	}
}

func TestVerifyEmailRejectsGarbageToken(t *testing.T) {
	err := newFixture(t).verifyEmail("not-a-jwt")
	if !errors.Is(err, errs.ErrActionTokenInvalid) {
		t.Fatalf("want bad request for garbage token, got %v", err)
	}
}

func TestResetPasswordSuccess(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com")
	token := f.mint(t, actor, models.PasswordResetActionTokenPurpose)

	err := f.resetPassword(token)
	if err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	err = crypto.Verify(newPassword, *f.Reload(actor).PasswordHash)
	if err != nil {
		t.Fatalf("stored hash does not verify against new password: %v", err)
	}
	if f.sessionsEnded(t, actor) == nil {
		t.Fatal("the reset must end every session the actor had")
	}
	err = f.resetPassword(token)
	if !errors.Is(err, errs.ErrActionTokenUsed) {
		t.Fatalf("want bad request for used reset token, got %v", err)
	}
}

func TestResetPasswordRejectsExpiredToken(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com", testseed.WithHash("old"))
	token := f.mint(t, actor, models.PasswordResetActionTokenPurpose)
	// The claim is still valid, but the anti-replay record has expired —
	// the record is the authority the token module checks.
	f.Exec(`UPDATE action_tokens SET created_at = NOW() - INTERVAL '2 hours', expires_at = NOW() - INTERVAL '1 hour'`)

	err := f.resetPassword(token)
	if !errors.Is(err, errs.ErrActionTokenExpired) {
		t.Fatalf("want bad request for expired reset token, got %v", err)
	}
	if hash := *f.Reload(actor).PasswordHash; hash != "old" {
		t.Fatalf("the password changed to %s", hash)
	}
}

// Neither answer tells a stranger whether the account exists.
func TestResendVerificationSilentNoOps(t *testing.T) {
	f := newFixture(t)
	f.Actor("verified@example.com", testseed.Verified)
	for name, email := range map[string]string{"unknown email": "user@example.com", "verified actor": "verified@example.com"} {
		err := f.ops.PostResendVerification(context.Background(), models.ResendVerificationInput{Email: values.Email(email)})
		if err != nil {
			t.Fatalf("%s must be a no-op, got %v", name, err)
		}
	}
	_ = mock.Verify(f.sender, mock.Never()).SendVerify(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project]())
}

func TestResendVerificationDispatches(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("user@example.com")

	err := f.ops.PostResendVerification(context.Background(), models.ResendVerificationInput{Email: values.Email(*actor.Email)})
	if err != nil {
		t.Fatalf("ResendVerification: %v", err)
	}
	to := mock.Captor[*models.Actor]()
	_ = mock.Verify(f.sender, mock.Once()).SendVerify(mock.AnyContext(), to.Capture(), mock.Any[*models.Project]())
	if to.Last().ID != actor.ID {
		t.Fatalf("sent to %+v, want %+v", to.Last(), actor)
	}
}

func TestForgotPasswordSilentNoOps(t *testing.T) {
	f := newFixture(t)
	f.Actor("oauth@example.com") // OAuth-only: no password to forget

	err := f.ops.PostForgotPassword(context.Background(), models.ForgotPasswordInput{Email: "oauth@example.com"})
	if err != nil {
		t.Fatalf("passwordless actor must be a no-op, got %v", err)
	}
	_ = mock.Verify(f.sender, mock.Never()).SendReset(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project]())
}

func TestForgotPasswordDispatches(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("user@example.com", testseed.WithHash("some-hash"))

	err := f.ops.PostForgotPassword(context.Background(), models.ForgotPasswordInput{Email: values.Email(*actor.Email)})
	if err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	to := mock.Captor[*models.Actor]()
	_ = mock.Verify(f.sender, mock.Once()).SendReset(mock.AnyContext(), to.Capture(), mock.Any[*models.Project]())
	if to.Last().ID != actor.ID {
		t.Fatalf("sent to %+v, want %+v", to.Last(), actor)
	}
}
