package emails

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/internal/tokens"
	"IdentityX/models"
	"IdentityX/ports"
	"lib/crypto"

	"github.com/TrieOH/ts/kit/jobs"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

const testHMAC = "test-hmac"

func stubSender(t *testing.T, ctrl *matchers.MockController, actionTokens ports.ActionTokenRepo) (*Sender, *[]SendAuthEmailArgs) {
	t.Helper()
	var enqueued []SendAuthEmailArgs
	enqueuer := mock.Mock[Enqueuer](ctrl)
	_ = mock.When(enqueuer.Enqueue(mock.AnyContext(), mock.Any[jobs.Job]())).
		ThenAnswer(func(args []any) []any {
			enqueued = append(enqueued, args[1].(SendAuthEmailArgs))
			return []any{nil}
		})
	mgr := tokens.NewActionTokenManager(actionTokens, []byte(testHMAC), tokens.ActionTokenConfig{
		VerifyTTL: 10 * time.Minute,
		ResetTTL:  10 * time.Minute,
	})
	return NewSender(mgr, "https://identityx.example.com", "IdentityX", enqueuer), &enqueued
}

func actorWithEmail() *models.Actor {
	email := new("user@example.com")
	return &models.Actor{ID: uuid.New(), Email: email, Type: models.HumanActorType}
}

func TestSenderSendVerifyPlatformActor(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := actorWithEmail()

	actionTokens := mock.Mock[ports.ActionTokenRepo](ctrl)
	_ = mock.When(actionTokens.Insert(mock.AnyContext(), mock.Any[models.ActionToken]())).
		ThenAnswer(func(args []any) []any {
			token := new(args[1].(models.ActionToken))
			return []any{token, nil}
		})

	sender, enqueued := stubSender(t, ctrl, actionTokens)
	err := sender.SendVerify(context.Background(), actor, nil)
	if err != nil {
		t.Fatalf("SendVerify: %v", err)
	}

	if len(*enqueued) != 1 {
		t.Fatalf("enqueued %d jobs, want 1", len(*enqueued))
	}
	job := (*enqueued)[0]
	if job.TemplateKind != string(models.VerifyEmailTemplateKind) {
		t.Fatalf("kind = %q, want verify", job.TemplateKind)
	}
	if job.BaseDomain != "https://identityx.example.com" {
		t.Fatalf("base = %q", job.BaseDomain)
	}
	if job.ProjectID != nil {
		t.Fatalf("platform actor must not carry project_id")
	}
	if job.Expiry != 10 {
		t.Fatalf("expiry = %d, want 10", job.Expiry)
	}

	// the token must be a verifiable HMAC JWT with the right claims
	claims := &models.ActionTokenClaims{}
	_, err = crypto.ParseHMACJWT(job.Token, claims, []byte(testHMAC))
	if err != nil {
		t.Fatalf("token does not parse: %v", err)
	}
	if claims.Subject != actor.ID.String() {
		t.Fatalf("sub = %q, want %q", claims.Subject, actor.ID)
	}
	if claims.Purpose != string(models.EmailVerifyActionTokenPurpose) {
		t.Fatalf("purpose = %q", claims.Purpose)
	}
}

func TestSenderSendResetRequiresDomain(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := actorWithEmail()
	project := &models.Project{ID: uuid.New(), Name: "Acme"} // no domain

	sender, _ := stubSender(t, ctrl, mock.Mock[ports.ActionTokenRepo](ctrl))
	err := sender.SendReset(context.Background(), actor, project)
	if err == nil || !strings.Contains(err.Error(), "no domain configured") {
		t.Fatalf("project without domain must fail, got %v", err)
	}
}

func TestSenderSendVerifyProjectActorUsesDomain(t *testing.T) {
	ctrl := mock.NewMockController(t)
	actor := actorWithEmail()
	domain := new("acme.example.com")
	project := &models.Project{ID: uuid.New(), Name: "Acme", Domain: domain}

	actionTokens := mock.Mock[ports.ActionTokenRepo](ctrl)
	_ = mock.When(actionTokens.Insert(mock.AnyContext(), mock.Any[models.ActionToken]())).
		ThenAnswer(func(args []any) []any {
			token := new(args[1].(models.ActionToken))
			return []any{token, nil}
		})

	sender, enqueued := stubSender(t, ctrl, actionTokens)
	err := sender.SendVerify(context.Background(), actor, project)
	if err != nil {
		t.Fatalf("SendVerify: %v", err)
	}
	job := (*enqueued)[0]
	if job.BaseDomain != "https://acme.example.com" {
		t.Fatalf("base = %q, want https://acme.example.com", job.BaseDomain)
	}
	if job.ProjectName != "Acme" {
		t.Fatalf("project name = %q", job.ProjectName)
	}
	if job.ProjectID == nil || *job.ProjectID != project.ID {
		t.Fatalf("project_id not carried")
	}
}
