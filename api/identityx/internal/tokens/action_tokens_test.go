package tokens

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/testseed"
	"IdentityX/models"
	"lib/crypto"
)

const testActionHMAC = "test-action-hmac"

// actionFixture is an ActionTokenManager over a database with an actor.
type actionFixture struct {
	*testseed.World

	mgr   *ActionTokenManager
	actor *models.Actor
}

func newActionFixture(t *testing.T) *actionFixture {
	t.Helper()
	w := testseed.New(t)
	return &actionFixture{World: w, actor: w.Actor("actor@trieoh.com"), mgr: NewActionTokenManager(w.DB, []byte(testActionHMAC), ActionTokenConfig{
		VerifyTTL: 10 * time.Minute,
		ResetTTL:  5 * time.Minute,
	})}
}

// minted is a fresh token, whose anti-replay record Mint stored.
func (f *actionFixture) minted(t *testing.T, purpose models.ActionTokenPurpose) string {
	t.Helper()
	token, _, err := f.mgr.Mint(context.Background(), purpose, f.actor.ID, nil)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	f.record(t, token)
	return token
}

func (f *actionFixture) record(t *testing.T, token string) *models.ActionToken {
	t.Helper()
	jti, err := uuid.Parse(openAction(t, token).ID)
	if err != nil {
		t.Fatalf("the token's id: %v", err)
	}
	record, err := f.DB.GetActionTokenByJTI(context.Background(), jti)
	if err != nil {
		t.Fatalf("Mint did not persist an anti-replay record: %v", err)
	}
	return record
}

func openAction(t *testing.T, token string) *models.ActionTokenClaims {
	t.Helper()
	claims := &models.ActionTokenClaims{}
	_, err := crypto.ParseHMACJWT(token, claims, []byte(testActionHMAC))
	if err != nil {
		t.Fatalf("token does not parse: %v", err)
	}
	return claims
}

func TestMintSignsAndPersists(t *testing.T) {
	f := newActionFixture(t)
	projectID := f.AProject("acme").ID

	token, _, err := f.mgr.Mint(context.Background(), models.EmailVerifyActionTokenPurpose, f.actor.ID, &projectID)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	claims, rec := openAction(t, token), f.record(t, token)
	if claims.Subject != f.actor.ID.String() {
		t.Fatalf("sub = %q, want %q", claims.Subject, f.actor.ID)
	}
	if claims.Purpose != string(models.EmailVerifyActionTokenPurpose) {
		t.Fatalf("purpose = %q", claims.Purpose)
	}
	if claims.ProjectID == nil || *claims.ProjectID != projectID {
		t.Fatalf("claim project_id not carried")
	}

	if rec.Purpose != models.EmailVerifyActionTokenPurpose {
		t.Fatalf("persisted purpose = %q", rec.Purpose)
	}
	if rec.ActorID != f.actor.ID {
		t.Fatalf("persisted actor = %q", rec.ActorID)
	}
	if rec.UsedAt != nil {
		t.Fatalf("fresh record must be unused")
	}
}

func TestMintTTLPerPurpose(t *testing.T) {
	f := newActionFixture(t)

	for purpose, want := range map[models.ActionTokenPurpose]time.Duration{
		models.EmailVerifyActionTokenPurpose:   10 * time.Minute,
		models.PasswordResetActionTokenPurpose: 5 * time.Minute,
	} {
		_, ttl, err := f.mgr.Mint(context.Background(), purpose, f.actor.ID, nil)
		if err != nil {
			t.Fatalf("Mint %s: %v", purpose, err)
		}
		if ttl != want {
			t.Fatalf("%s ttl = %v, want %v", purpose, ttl, want)
		}
	}
}

func TestMintUnknownPurposeFails(t *testing.T) {
	f := newActionFixture(t)
	_, _, err := f.mgr.Mint(context.Background(), models.ActionTokenPurpose("bogus"), f.actor.ID, nil)
	if err == nil || !strings.Contains(err.Error(), "unknown action token purpose") {
		t.Fatalf("unknown purpose must fail internal, got %v", err)
	}
}

func TestRedeemSuccess(t *testing.T) {
	f := newActionFixture(t)
	token := f.minted(t, models.EmailVerifyActionTokenPurpose)

	got, err := f.mgr.Redeem(context.Background(), models.EmailVerifyActionTokenPurpose, token)
	if err != nil {
		t.Fatalf("Redeem: %v", err)
	}
	if got != f.actor.ID {
		t.Fatalf("redeemed actor = %q, want %q", got, f.actor.ID)
	}
	if f.record(t, token).UsedAt == nil {
		t.Fatal("the record isn't consumed")
	}
}

func TestRedeemRejectsAnInvalidToken(t *testing.T) {
	f := newActionFixture(t)
	reset := f.minted(t, models.PasswordResetActionTokenPurpose)
	unknown := f.minted(t, models.EmailVerifyActionTokenPurpose)
	f.Exec(`DELETE FROM action_tokens WHERE purpose = $1`, models.EmailVerifyActionTokenPurpose)

	for name, token := range map[string]string{"wrong purpose": reset, "garbage": "not-a-jwt", "unknown record": unknown} {
		_, err := f.mgr.Redeem(context.Background(), models.EmailVerifyActionTokenPurpose, token)
		if !errors.Is(err, errs.ErrActionTokenInvalid) {
			t.Fatalf("%s must be bad request, got %v", name, err)
		}
	}
	if f.record(t, reset).UsedAt != nil {
		t.Fatal("a refused token was consumed")
	}
}

func TestRedeemUsed(t *testing.T) {
	f := newActionFixture(t)
	token := f.minted(t, models.EmailVerifyActionTokenPurpose)
	f.Exec(`UPDATE action_tokens SET used_at = NOW()`)

	got, err := f.mgr.Redeem(context.Background(), models.EmailVerifyActionTokenPurpose, token)
	if !errors.Is(err, errs.ErrActionTokenUsed) {
		t.Fatalf("used token must be bad request, got %v", err)
	}
	if got != f.actor.ID {
		t.Fatalf("used error must still carry the actor id, got %q", got)
	}
}

func TestRedeemExpired(t *testing.T) {
	f := newActionFixture(t)
	token := f.minted(t, models.EmailVerifyActionTokenPurpose)
	// The claim is still valid, but the anti-replay record has expired —
	// the record is the authority the token module checks.
	f.Exec(`UPDATE action_tokens SET created_at = NOW() - INTERVAL '2 hours', expires_at = NOW() - INTERVAL '1 hour'`)

	got, err := f.mgr.Redeem(context.Background(), models.EmailVerifyActionTokenPurpose, token)
	if !errors.Is(err, errs.ErrActionTokenExpired) {
		t.Fatalf("expired token must be bad request, got %v", err)
	}
	if got != f.actor.ID {
		t.Fatalf("expired error must still carry the actor id, got %q", got)
	}
	if f.record(t, token).UsedAt != nil {
		t.Fatal("an expired token was consumed")
	}
}

// Another request redeems the token right before this one consumes it.
func TestRedeemConcurrentConsume(t *testing.T) {
	f := newActionFixture(t)
	token := f.minted(t, models.EmailVerifyActionTokenPurpose)
	hooked := f.Hook(func(sql string) error {
		if testseed.IsQuery(sql, "ConsumeActionToken") {
			f.Exec(`UPDATE action_tokens SET used_at = NOW()`)
		}
		return nil
	})
	f.mgr.db = hooked.DB

	got, err := f.mgr.Redeem(context.Background(), models.EmailVerifyActionTokenPurpose, token)
	if !errors.Is(err, errs.ErrActionTokenUsed) {
		t.Fatalf("concurrent consume must be bad request, got %v", err)
	}
	if got != f.actor.ID {
		t.Fatalf("concurrent consume must still carry the actor id, got %q", got)
	}
}

func TestDeleteExpired(t *testing.T) {
	f := newActionFixture(t)
	f.minted(t, models.EmailVerifyActionTokenPurpose)
	f.Exec(`UPDATE action_tokens SET created_at = NOW() - INTERVAL '2 hours', expires_at = NOW() - INTERVAL '1 hour'`)
	kept := f.minted(t, models.PasswordResetActionTokenPurpose)

	err := f.mgr.DeleteExpired(context.Background())
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if n := testseed.Read[int](f.World, `SELECT count(*) FROM action_tokens`); n != 1 {
		t.Fatalf("%d tokens left, want the one still valid", n)
	}
	f.record(t, kept)
}
