package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TrieOH/ts/kit/values"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"
)

const oldPassword = "OldPassword1!"

func (f *fixture) changePassword(ctx context.Context, current string) error {
	return f.ops.PostChangePassword(ctx, testseed.Caller(ctx), models.ChangePasswordInput{CurrentPassword: current, NewPassword: newPassword})
}

func TestPostChangePasswordRejectsNonHuman(t *testing.T) {
	f := newFixture(t)
	for _, actorType := range []models.ActorType{models.ServiceActorType, models.MachineActorType} {
		err := f.changePassword(notHuman(actorType), oldPassword)
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("actorType=%s: got %v, want ErrHumanOnly", actorType, err)
		}
	}
}

func TestPostChangePasswordRejectsOAuthOnlyAccount(t *testing.T) {
	f := newFixture(t)

	err := f.changePassword(testseed.As(f.Actor("oauth@example.com")), oldPassword)
	if !errors.Is(err, errs.ErrNoPasswordSet) {
		t.Fatalf("got %v, want ErrNoPasswordSet", err)
	}
}

func TestPostChangePasswordRejectsWrongCurrentPassword(t *testing.T) {
	f := newFixture(t)
	actor := f.Actor("actor@example.com", signsInWith(t, oldPassword))

	err := f.changePassword(testseed.As(actor), "WrongPass1!")
	if !errors.Is(err, errs.ErrInvalidCurrentPassword) {
		t.Fatalf("got %v, want ErrInvalidCurrentPassword", err)
	}
	if *f.Reload(actor).PasswordHash != *actor.PasswordHash {
		t.Fatal("the password changed")
	}
}

// eachScope runs a test as a platform actor and as a project's own user.
func eachScope(t *testing.T, test func(t *testing.T, f *fixture, actor *models.Actor)) {
	t.Helper()
	t.Run("platform actor", func(t *testing.T) {
		f := newFixture(t)
		test(t, f, f.Actor("actor@example.com", signsInWith(t, oldPassword)))
	})
	t.Run("project actor", func(t *testing.T) {
		f := newFixture(t)
		test(t, f, f.Actor("actor@example.com", signsInWith(t, oldPassword), testseed.InProject(f.AProject("acme").ID)))
	})
}

func TestPostChangePasswordUpdatesHashAndRevokesSessions(t *testing.T) {
	eachScope(t, func(t *testing.T, f *fixture, actor *models.Actor) {
		t.Helper()
		err := f.changePassword(testseed.As(actor), oldPassword)
		if err != nil {
			t.Fatalf("PostChangePassword: %v", err)
		}
		err = crypto.Verify(newPassword, *f.Reload(actor).PasswordHash)
		if err != nil {
			t.Fatalf("new password hash did not verify: %v", err)
		}
		if reason := f.sessionsEnded(t, actor); reason == nil || *reason != "password_changed" {
			t.Fatalf("unexpected reason: %v", reason)
		}
	})
}

func TestPostLogoutAllRejectsNonHuman(t *testing.T) {
	f := newFixture(t)
	for _, actorType := range []models.ActorType{models.ServiceActorType, models.MachineActorType} {
		ctx := notHuman(actorType)
		err := f.ops.PostLogoutAll(ctx, testseed.Caller(ctx))
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("actorType=%s: got %v, want ErrHumanOnly", actorType, err)
		}
	}
	if n := testseed.Read[int](f.World, `SELECT count(*) FROM blacklist_entries`); n != 0 {
		t.Fatalf("a refused logout left %d blacklist entries", n)
	}
}

func TestPostLogoutAllRevokesAllSessions(t *testing.T) {
	eachScope(t, func(t *testing.T, f *fixture, actor *models.Actor) {
		t.Helper()
		ctx := testseed.As(actor)
		err := f.ops.PostLogoutAll(ctx, testseed.Caller(ctx))
		if err != nil {
			t.Fatalf("PostLogoutAll: %v", err)
		}
		if reason := f.sessionsEnded(t, actor); reason == nil || *reason != "logout_all" {
			t.Fatalf("unexpected reason: %v", reason)
		}
	})
}

func (f *fixture) changeEmail(ctx context.Context, to string) error {
	return f.ops.PostChangeEmail(ctx, testseed.Caller(ctx), models.ChangeEmailInput{NewEmail: sentEmail(to)})
}

// sentEmail is an address as the server hands it over: normalized.
func sentEmail(s string) values.Email { return values.Email(s).Normalize() }

func TestPostChangeEmailValidations(t *testing.T) {
	t.Run("rejects non-human", func(t *testing.T) {
		err := newFixture(t).changeEmail(notHuman(models.ServiceActorType), "new@example.com")
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("got %v, want ErrHumanOnly", err)
		}
	})

	t.Run("rejects same email", func(t *testing.T) {
		f := newFixture(t)
		err := f.changeEmail(testseed.As(f.Actor("alice@example.com")), " ALICE@example.com ")
		if !errors.Is(err, errs.ErrSameEmail) {
			t.Fatalf("got %v, want ErrSameEmail", err)
		}
	})

	t.Run("does not reveal a taken email at request time", func(t *testing.T) {
		f := newFixture(t)
		now := time.Now().Truncate(time.Microsecond)
		f.ops.Now = func() time.Time { return now }
		alice, bob := f.Actor("alice@example.com"), f.Actor("bob@example.com")

		err := f.changeEmail(testseed.As(alice), *bob.Email)
		if err != nil {
			t.Fatalf("got %v, want success indistinguishable from a free address", err)
		}
		type request struct {
			Old, New  string
			Distinct  bool
			ExpiresAt time.Time
		}
		rows, err := f.Pool.Query(context.Background(), `SELECT old_email, new_email, old_token_hash <> new_token_hash, expires_at FROM email_change_requests WHERE actor_id = $1`, alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []request
		for rows.Next() {
			var r request
			err = rows.Scan(&r.Old, &r.New, &r.Distinct, &r.ExpiresAt)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, r)
		}
		if len(got) != 1 || got[0].New != *bob.Email || got[0].Old != *alice.Email || !got[0].Distinct {
			t.Fatalf("unexpected requests: %+v", got)
		}
		if want := now.Add(models.EmailChangeTTL); !got[0].ExpiresAt.Equal(want) {
			t.Fatalf("expires_at = %v, want %v", got[0].ExpiresAt, want)
		}
	})
}

// emailChange is a request of actor's to move to new@example.com, and the
// tokens sent to its two addresses.
type emailChange struct {
	request  *models.EmailChangeRequest
	old, new string
}

func (f *fixture) emailChange(t *testing.T, actor *models.Actor, expires time.Duration) emailChange {
	t.Helper()
	rawOld, oldHash, err := GenerateEmailChangeToken()
	if err != nil {
		t.Fatal(err)
	}
	rawNew, newHash, err := GenerateEmailChangeToken()
	if err != nil {
		t.Fatal(err)
	}
	request, err := f.DB.CreateEmailChangeRequest(context.Background(), sqlc.CreateEmailChangeRequestParams{
		ActorID: actor.ID, OldEmail: *actor.Email, NewEmail: "new@example.com",
		OldTokenHash: oldHash, NewTokenHash: newHash, ExpiresAt: time.Now().Add(expires),
	})
	if err != nil {
		t.Fatalf("seed request: %v", err)
	}
	return emailChange{request, rawOld, rawNew}
}

func (f *fixture) confirm(token string) (*models.ConfirmEmailChangeOutput, error) {
	return f.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: token})
}

func TestPostConfirmEmailChangeErrorsAndPartialConfirmation(t *testing.T) {
	t.Run("unknown token", func(t *testing.T) {
		_, err := newFixture(t).confirm("bogus")
		if !errors.Is(err, errs.ErrInvalidEmailChangeToken) {
			t.Fatalf("got %v, want ErrInvalidEmailChangeToken", err)
		}
	})

	t.Run("already completed", func(t *testing.T) {
		f := newFixture(t)
		change := f.emailChange(t, f.Actor("old@example.com"), time.Hour)
		f.Exec(`UPDATE email_change_requests SET completed_at = NOW()`)

		_, err := f.confirm(change.old)
		if !errors.Is(err, errs.ErrEmailChangeAlreadyCompleted) {
			t.Fatalf("got %v, want ErrEmailChangeAlreadyCompleted", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		f := newFixture(t)
		change := f.emailChange(t, f.Actor("old@example.com"), -time.Second)

		_, err := f.confirm(change.old)
		if !errors.Is(err, errs.ErrEmailChangeExpired) {
			t.Fatalf("got %v, want ErrEmailChangeExpired", err)
		}
	})

	t.Run("confirming old token alone does not swap email", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Actor("old@example.com")
		change := f.emailChange(t, actor, time.Hour)

		out, err := f.confirm(change.old)
		if err != nil {
			t.Fatalf("PostConfirmEmailChange: %v", err)
		}
		if out.Completed || !out.OldConfirmed || out.NewConfirmed {
			t.Fatalf("unexpected output: %+v", out)
		}
		if email := *f.Reload(actor).Email; email != "old@example.com" {
			t.Fatalf("the email is already %s", email)
		}
	})
}

func TestPostConfirmEmailChangeSingleUseAndStale(t *testing.T) {
	t.Run("replaying a confirmed side is refused", func(t *testing.T) {
		f := newFixture(t)
		change := f.emailChange(t, f.Actor("old@example.com"), time.Hour)
		_, err := f.confirm(change.new)
		if err != nil {
			t.Fatalf("first confirmation: %v", err)
		}

		_, err = f.confirm(change.new)
		if !errors.Is(err, errs.ErrInvalidEmailChangeToken) {
			t.Fatalf("got %v, want ErrInvalidEmailChangeToken", err)
		}
	})

	t.Run("actor email moved on since the request", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Actor("old@example.com")
		change := f.emailChange(t, actor, time.Hour)
		_, err := f.confirm(change.new)
		if err != nil {
			t.Fatalf("first confirmation: %v", err)
		}
		f.Exec(`UPDATE actors SET email = 'someone-else@example.com' WHERE id = $1`, actor.ID)

		_, err = f.confirm(change.old)
		if !errors.Is(err, errs.ErrInvalidEmailChangeToken) {
			t.Fatalf("got %v, want ErrInvalidEmailChangeToken", err)
		}
		if email := *f.Reload(actor).Email; email != "someone-else@example.com" {
			t.Fatalf("the email changed to %s", email)
		}
	})
}
