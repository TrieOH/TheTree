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

type securityStubs struct {
	ops          *Operations
	actors       ports.ActorRepo
	projects     ports.ProjectRepo
	blacklist    ports.BlacklistRepo
	emailChanges ports.EmailChangeRepo
	emailSender  ports.EmailSender
	now          time.Time
}

func newSecurityStubs(t *testing.T, ctrl *matchers.MockController) securityStubs {
	t.Helper()
	actors := mock.Mock[ports.ActorRepo](ctrl)
	projects := mock.Mock[ports.ProjectRepo](ctrl)
	blacklist := mock.Mock[ports.BlacklistRepo](ctrl)
	emailChanges := mock.Mock[ports.EmailChangeRepo](ctrl)
	emailSender := mock.Mock[ports.EmailSender](ctrl)
	fixedNow := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	tokMgr := tokens.NewManager(
		mock.Mock[ports.CryptoKeysRepo](ctrl),
		blacklist,
		actors,
		projects,
		tokens.Config{RefreshTTL: 7 * 24 * time.Hour},
		tokens.WithClock(func() time.Time { return fixedNow }),
	)

	ops := New(Deps{
		Actors:       actors,
		Projects:     projects,
		EmailChanges: emailChanges,
		EmailSender:  emailSender,
		Tokens:       tokMgr,
		Tx:           database.NoTx{},
		Now:          func() time.Time { return fixedNow },
	})
	return securityStubs{
		ops:          ops,
		actors:       actors,
		projects:     projects,
		blacklist:    blacklist,
		emailChanges: emailChanges,
		emailSender:  emailSender,
		now:          fixedNow,
	}
}

func TestPostChangePasswordRejectsNonHuman(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newSecurityStubs(t, ctrl)

	for _, actorType := range []models.ActorType{models.ServiceActorType, models.MachineActorType} {
		err := s.ops.PostChangePassword(authCtx(uuid.New(), nil, actorType), models.ChangePasswordInput{
			CurrentPassword: "OldPassword1!",
			NewPassword:     "NewPassword1!",
		})
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("actorType=%s: got %v, want ErrHumanOnly", actorType, err)
		}
	}
}

func TestPostChangePasswordRejectsOAuthOnlyAccount(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newSecurityStubs(t, ctrl)
	actorID := uuid.New()

	_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
		ThenReturn(&models.Actor{ID: actorID, Type: models.HumanActorType, PasswordHash: nil}, nil)

	err := s.ops.PostChangePassword(authCtx(actorID, nil, models.HumanActorType), models.ChangePasswordInput{
		CurrentPassword: "OldPassword1!",
		NewPassword:     "NewPassword1!",
	})
	if !errors.Is(err, errs.ErrNoPasswordSet) {
		t.Fatalf("got %v, want ErrNoPasswordSet", err)
	}
}

func TestPostChangePasswordRejectsWrongCurrentPassword(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newSecurityStubs(t, ctrl)
	actorID := uuid.New()
	hash, err := crypto.Hash("CorrectPass1!", crypto.Default)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
		ThenReturn(&models.Actor{ID: actorID, Type: models.HumanActorType, PasswordHash: &hash}, nil)

	err = s.ops.PostChangePassword(authCtx(actorID, nil, models.HumanActorType), models.ChangePasswordInput{
		CurrentPassword: "WrongPass1!",
		NewPassword:     "NewPassword1!",
	})
	if !errors.Is(err, errs.ErrInvalidCurrentPassword) {
		t.Fatalf("got %v, want ErrInvalidCurrentPassword", err)
	}
	_ = mock.Verify(s.actors, mock.Never()).UpdatePasswordHash(mock.AnyContext(), mock.Any[uuid.UUID](), mock.AnyString())
}

func TestPostChangePasswordUpdatesHashAndRevokesSessions(t *testing.T) {
	projID := new(uuid.New())
	for _, tc := range []struct {
		name      string
		projectID *uuid.UUID
	}{
		{name: "platform actor", projectID: nil},
		{name: "project actor", projectID: projID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := mock.NewMockController(t)
			s := newSecurityStubs(t, ctrl)
			actorID := uuid.New()
			oldHash, err := crypto.Hash("OldPassword1!", crypto.Default)
			if err != nil {
				t.Fatalf("hash: %v", err)
			}

			_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
				ThenReturn(&models.Actor{ID: actorID, ProjectID: tc.projectID, Type: models.HumanActorType, PasswordHash: &oldHash}, nil)
			_ = mock.When(s.actors.UpdatePasswordHash(mock.AnyContext(), mock.Equal(actorID), mock.AnyString())).ThenReturn(nil)
			_ = mock.When(s.blacklist.Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())).ThenReturn(nil)

			err = s.ops.PostChangePassword(authCtx(actorID, tc.projectID, models.HumanActorType), models.ChangePasswordInput{
				CurrentPassword: "OldPassword1!",
				NewPassword:     "NewPassword2!",
			})
			if err != nil {
				t.Fatalf("PostChangePassword: %v", err)
			}

			hashCaptor := mock.Captor[string]()
			_ = mock.Verify(s.actors, mock.Once()).UpdatePasswordHash(mock.AnyContext(), mock.Equal(actorID), hashCaptor.Capture())
			err = crypto.Verify("NewPassword2!", hashCaptor.Last())
			if err != nil {
				t.Fatalf("new password hash did not verify: %v", err)
			}

			entryCaptor := mock.Captor[models.BlacklistEntry]()
			_ = mock.Verify(s.blacklist, mock.Once()).Put(mock.AnyContext(), entryCaptor.Capture())
			entry := entryCaptor.Last()
			if entry.Type != models.BlacklistEntryTypeActor || entry.Target != actorID.String() {
				t.Fatalf("unexpected blacklist entry: %+v", entry)
			}
			if entry.Reason == nil || *entry.Reason != "password_changed" {
				t.Fatalf("unexpected reason: %v", entry.Reason)
			}
		})
	}
}

func TestPostLogoutAllRejectsNonHuman(t *testing.T) {
	ctrl := mock.NewMockController(t)
	s := newSecurityStubs(t, ctrl)

	for _, actorType := range []models.ActorType{models.ServiceActorType, models.MachineActorType} {
		err := s.ops.PostLogoutAll(authCtx(uuid.New(), nil, actorType))
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("actorType=%s: got %v, want ErrHumanOnly", actorType, err)
		}
	}
	_ = mock.Verify(s.blacklist, mock.Never()).Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())
}

func TestPostLogoutAllRevokesAllSessions(t *testing.T) {
	projID := new(uuid.New())
	for _, tc := range []struct {
		name      string
		projectID *uuid.UUID
	}{
		{name: "platform actor", projectID: nil},
		{name: "project actor", projectID: projID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := mock.NewMockController(t)
			s := newSecurityStubs(t, ctrl)
			actorID := uuid.New()

			_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
				ThenReturn(&models.Actor{ID: actorID, ProjectID: tc.projectID, Type: models.HumanActorType}, nil)
			_ = mock.When(s.blacklist.Put(mock.AnyContext(), mock.Any[models.BlacklistEntry]())).ThenReturn(nil)

			err := s.ops.PostLogoutAll(authCtx(actorID, tc.projectID, models.HumanActorType))
			if err != nil {
				t.Fatalf("PostLogoutAll: %v", err)
			}

			entryCaptor := mock.Captor[models.BlacklistEntry]()
			_ = mock.Verify(s.blacklist, mock.Once()).Put(mock.AnyContext(), entryCaptor.Capture())
			entry := entryCaptor.Last()
			if entry.Type != models.BlacklistEntryTypeActor || entry.Target != actorID.String() {
				t.Fatalf("unexpected blacklist entry: %+v", entry)
			}
			if entry.Reason == nil || *entry.Reason != "logout_all" {
				t.Fatalf("unexpected reason: %v", entry.Reason)
			}
		})
	}
}

func TestPostChangeEmailValidations(t *testing.T) {
	t.Run("rejects non-human", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		err := s.ops.PostChangeEmail(authCtx(uuid.New(), nil, models.ServiceActorType), models.ChangeEmailInput{NewEmail: "new@example.com"})
		if !errors.Is(err, errs.ErrHumanOnly) {
			t.Fatalf("got %v, want ErrHumanOnly", err)
		}
	})

	t.Run("rejects same email", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		actorID := uuid.New()
		oldEmail := new("alice@example.com")
		_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
			ThenReturn(&models.Actor{ID: actorID, Email: oldEmail, Type: models.HumanActorType}, nil)

		err := s.ops.PostChangeEmail(authCtx(actorID, nil, models.HumanActorType), models.ChangeEmailInput{NewEmail: " ALICE@example.com "})
		if !errors.Is(err, errs.ErrSameEmail) {
			t.Fatalf("got %v, want ErrSameEmail", err)
		}
	})

	t.Run("does not reveal a taken email at request time", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		actorID := uuid.New()
		oldEmail := "alice@example.com"
		takenEmail := "bob@example.com"
		_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
			ThenReturn(&models.Actor{ID: actorID, Email: &oldEmail, Type: models.HumanActorType}, nil)
		_ = mock.When(s.actors.GetByEmail(mock.AnyContext(), mock.Equal(takenEmail), mock.Any[*uuid.UUID]())).
			ThenReturn(&models.Actor{ID: uuid.New(), Email: &takenEmail}, nil)
		_ = mock.When(s.emailChanges.DeleteActiveByActor(mock.AnyContext(), mock.Equal(actorID))).ThenReturn(nil)
		_ = mock.When(s.emailChanges.Create(mock.AnyContext(), mock.Any[models.EmailChangeRequest]())).
			ThenReturn(&models.EmailChangeRequest{ID: uuid.New()}, nil)
		_ = mock.When(s.emailSender.SendEmailChange(mock.AnyContext(), mock.Any[*models.Actor](), mock.Any[*models.Project](),
			mock.AnyString(), mock.AnyString(), mock.AnyString())).ThenReturn(nil)

		err := s.ops.PostChangeEmail(authCtx(actorID, nil, models.HumanActorType), models.ChangeEmailInput{NewEmail: takenEmail})
		if err != nil {
			t.Fatalf("got %v, want success indistinguishable from a free address", err)
		}
		reqCaptor := mock.Captor[models.EmailChangeRequest]()
		_, _ = mock.Verify(s.emailChanges, mock.Once()).Create(mock.AnyContext(), reqCaptor.Capture())
		got := reqCaptor.Last()
		if got.NewEmail != takenEmail || got.OldEmail != oldEmail || got.OldTokenHash == got.NewTokenHash {
			t.Fatalf("unexpected request: %+v", got)
		}
		if !got.ExpiresAt.Equal(s.now.Add(models.EmailChangeTTL)) {
			t.Fatalf("expires_at = %v, want %v", got.ExpiresAt, s.now.Add(models.EmailChangeTTL))
		}
		_, _ = mock.Verify(s.actors, mock.Never()).GetByEmail(mock.AnyContext(), mock.AnyString(), mock.Any[*uuid.UUID]())
	})
}

func TestPostConfirmEmailChangeErrorsAndPartialConfirmation(t *testing.T) {
	t.Run("unknown token", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		_ = mock.When(s.emailChanges.GetByTokenHash(mock.AnyContext(), mock.AnyString())).
			ThenReturn(nil, errs.ErrInvalidEmailChangeToken)

		_, err := s.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: "bogus"})
		if !errors.Is(err, errs.ErrInvalidEmailChangeToken) {
			t.Fatalf("got %v, want ErrInvalidEmailChangeToken", err)
		}
	})

	t.Run("already completed", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		done := new(s.now.Add(-time.Minute))
		_ = mock.When(s.emailChanges.GetByTokenHash(mock.AnyContext(), mock.AnyString())).
			ThenReturn(&models.EmailChangeRequest{ID: uuid.New(), CompletedAt: done, ExpiresAt: s.now.Add(time.Hour)}, nil)

		_, err := s.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: "tok"})
		if !errors.Is(err, errs.ErrEmailChangeAlreadyCompleted) {
			t.Fatalf("got %v, want ErrEmailChangeAlreadyCompleted", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		_ = mock.When(s.emailChanges.GetByTokenHash(mock.AnyContext(), mock.AnyString())).
			ThenReturn(&models.EmailChangeRequest{ID: uuid.New(), ExpiresAt: s.now.Add(-time.Second)}, nil)

		_, err := s.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: "tok"})
		if !errors.Is(err, errs.ErrEmailChangeExpired) {
			t.Fatalf("got %v, want ErrEmailChangeExpired", err)
		}
	})

	t.Run("confirming old token alone does not swap email", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		reqID := uuid.New()
		rawOld := "raw-old-token"
		oldHash := HashEmailChangeToken(rawOld)
		confirmed := new(s.now)
		req := &models.EmailChangeRequest{
			ID:           reqID,
			ActorID:      uuid.New(),
			OldEmail:     "old@example.com",
			NewEmail:     "new@example.com",
			OldTokenHash: oldHash,
			NewTokenHash: "other-hash",
			ExpiresAt:    s.now.Add(time.Hour),
		}
		_ = mock.When(s.emailChanges.GetByTokenHash(mock.AnyContext(), mock.Equal(oldHash))).ThenReturn(req, nil)
		_ = mock.When(s.emailChanges.ConfirmOld(mock.AnyContext(), mock.Equal(reqID))).ThenReturn(&models.EmailChangeRequest{
			ID:             reqID,
			ActorID:        req.ActorID,
			OldEmail:       req.OldEmail,
			NewEmail:       req.NewEmail,
			OldTokenHash:   oldHash,
			NewTokenHash:   req.NewTokenHash,
			OldConfirmedAt: confirmed,
			ExpiresAt:      req.ExpiresAt,
		}, nil)

		out, err := s.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: rawOld})
		if err != nil {
			t.Fatalf("PostConfirmEmailChange: %v", err)
		}
		if out.Completed || !out.OldConfirmed || out.NewConfirmed {
			t.Fatalf("unexpected output: %+v", out)
		}
		_ = mock.Verify(s.actors, mock.Never()).UpdateEmail(mock.AnyContext(), mock.Any[uuid.UUID](), mock.AnyString(), mock.Any[time.Time]())
	})
}

func TestPostConfirmEmailChangeSingleUseAndStale(t *testing.T) {
	t.Run("replaying a confirmed side is refused", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		raw := "raw-new-token"
		hash := HashEmailChangeToken(raw)
		confirmed := new(s.now.Add(-time.Minute))
		_ = mock.When(s.emailChanges.GetByTokenHash(mock.AnyContext(), mock.Equal(hash))).ThenReturn(&models.EmailChangeRequest{
			ID: uuid.New(), OldTokenHash: "other", NewTokenHash: hash, NewConfirmedAt: confirmed, ExpiresAt: s.now.Add(time.Hour),
		}, nil)

		_, err := s.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: raw})
		if !errors.Is(err, errs.ErrInvalidEmailChangeToken) {
			t.Fatalf("got %v, want ErrInvalidEmailChangeToken", err)
		}
		_, _ = mock.Verify(s.emailChanges, mock.Never()).ConfirmNew(mock.AnyContext(), mock.Any[uuid.UUID]())
	})

	t.Run("actor email moved on since the request", func(t *testing.T) {
		ctrl := mock.NewMockController(t)
		s := newSecurityStubs(t, ctrl)
		raw := "raw-old-token"
		hash := HashEmailChangeToken(raw)
		reqID, actorID := uuid.New(), uuid.New()
		confirmed := new(s.now.Add(-time.Minute))
		req := models.EmailChangeRequest{
			ID: reqID, ActorID: actorID, OldEmail: "old@example.com", NewEmail: "new@example.com",
			OldTokenHash: hash, NewTokenHash: "other", NewConfirmedAt: confirmed, ExpiresAt: s.now.Add(time.Hour),
		}
		_ = mock.When(s.emailChanges.GetByTokenHash(mock.AnyContext(), mock.Equal(hash))).ThenReturn(&req, nil)
		both := req
		both.OldConfirmedAt = &s.now
		_ = mock.When(s.emailChanges.ConfirmOld(mock.AnyContext(), mock.Equal(reqID))).ThenReturn(&both, nil)
		current := new("someone-else@example.com")
		_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(actorID))).
			ThenReturn(&models.Actor{ID: actorID, Email: current, Type: models.HumanActorType}, nil)

		_, err := s.ops.PostConfirmEmailChange(context.Background(), models.ConfirmEmailChangeInput{Token: raw})
		if !errors.Is(err, errs.ErrInvalidEmailChangeToken) {
			t.Fatalf("got %v, want ErrInvalidEmailChangeToken", err)
		}
		_ = mock.Verify(s.actors, mock.Never()).UpdateEmail(mock.AnyContext(), mock.Any[uuid.UUID](), mock.AnyString(), mock.Any[time.Time]())
	})
}
