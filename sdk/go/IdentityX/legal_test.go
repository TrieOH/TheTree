package idx

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

// The claim's name and format are IdentityX's, so the token is written by
// hand instead of with this package's own types.
func TestVerifyAccessTokenReadsTheLegalDeadline(t *testing.T) {
	v := newVerifier(t)
	sign := func(subject map[string]any) string {
		subject["id"], subject["type"] = uuid.New().String(), "human"
		return v.sign(t, jwt.MapClaims{
			"iss":     DefaultIssuer,
			"aud":     []string{v.client.projectID.String()},
			"exp":     time.Now().Add(time.Hour).Unix(),
			"subject": subject,
		})
	}

	claims, err := v.client.Tokens.VerifyAccessToken(context.Background(), sign(map[string]any{"legal_acceptance_due": "2027-01-31T03:00:00Z"}))
	if err != nil {
		t.Fatalf("VerifyAccessToken: %v", err)
	}
	want := time.Date(2027, time.January, 31, 3, 0, 0, 0, time.UTC)
	if due := claims.Sub.LegalAcceptanceDue; due == nil || !due.Equal(want) {
		t.Fatalf("LegalAcceptanceDue = %v, want %v", due, want)
	}

	claims, err = v.client.Tokens.VerifyAccessToken(context.Background(), sign(map[string]any{}))
	if err != nil {
		t.Fatalf("VerifyAccessToken without the claim: %v", err)
	}
	if claims.Sub.LegalAcceptanceDue != nil {
		t.Fatalf("LegalAcceptanceDue = %v, want nil", claims.Sub.LegalAcceptanceDue)
	}
}

func TestLegalAcceptanceOverdue(t *testing.T) {
	due := time.Date(2027, time.January, 31, 3, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		due  *time.Time
		cred CredentialType
		typ  ActorType
		now  time.Time
		want bool
	}{
		"nothing to accept":   {nil, TokenCredentialType, HumanActorType, due, false},
		"before the deadline": {&due, TokenCredentialType, HumanActorType, due.Add(-time.Second), false},
		"at the deadline":     {&due, TokenCredentialType, HumanActorType, due, true},
		"past it":             {&due, TokenCredentialType, HumanActorType, due.Add(time.Second), true},
		"past it, service":    {&due, TokenCredentialType, ServiceActorType, due.Add(time.Second), false},
		"past it, API key":    {&due, APIKeyCredentialType, HumanActorType, due.Add(time.Second), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ident := &Identity{Sub: Subject{Type: tc.typ}, Cred: Credential{Type: tc.cred}, LegalAcceptanceDue: tc.due}
			if got := ident.LegalAcceptanceOverdue(tc.now); got != tc.want {
				t.Fatalf("overdue = %v, want %v", got, tc.want)
			}
		})
	}
}
