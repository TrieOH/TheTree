package authn

import (
	"context"
	"errors"
	"testing"

	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup"
	"IdentityX/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

const newPassword = "NewPassword123!"

func (f *fixture) resetPassword(token string) error {
	return f.ops.PostResetPassword(context.Background(), models.ResetPasswordInput{Token: token, Password: newPassword})
}

func TestResetPasswordRejectsExpiredToken(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@trieoh.com", testsetup.WithHash("old"))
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

func TestForgotPasswordSilentNoOps(t *testing.T) {
	f := newFixture(t)
	f.Actor("oauth@example.com") // OAuth-only: no password to forget

	err := f.ops.PostForgotPassword(context.Background(), models.ForgotPasswordInput{Email: "oauth@example.com"})
	if err != nil {
		t.Fatalf("passwordless actor must be a no-op, got %v", err)
	}
	_ = mock.Verify(f.sender, mock.Never()).SendReset(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project]())
}
