package idxtest

import (
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// Person has an account in the project. What changes about them shows in the
// tokens they get from then on, as when somebody refreshes their session.
type Person struct {
	ID    uuid.UUID
	Email string

	identityx *IdentityX

	// The rest is behind identityx.mu.
	created  time.Time
	verified *time.Time
	closed   *time.Time
	legalDue *time.Time
}

// Token signs them in.
func (p *Person) Token() string {
	p.identityx.mu.Lock()
	defer p.identityx.mu.Unlock()
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, idx.AccessClaims{
		ID:        uuid.New().String(),
		Issuer:    idx.DefaultIssuer,
		Audience:  jwt.ClaimStrings{p.identityx.ProjectID.String()},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		Sub: idx.AccessSub{
			ID: p.ID, ProjectID: &p.identityx.ProjectID, Email: &p.Email, Type: idx.HumanActorType,
			VerifiedAt: p.verified, LegalAcceptanceDue: p.legalDue,
		},
	})
	token.Header["kid"] = keyID
	signed, err := token.SignedString(p.identityx.key)
	if err != nil {
		panic(err) // the key and the claims are ours
	}
	p.identityx.tokens[signed] = p
	return signed
}

// Unverify makes it an address nobody checked.
func (p *Person) Unverify() { p.set(func() { p.verified = nil }) }

// Verify is when they open the link in the email.
func (p *Person) Verify() { p.set(func() { p.verified = new(time.Now()) }) }

// Close closes their account, as they can do themselves.
func (p *Person) Close() { p.CloseAt(time.Now()) }

// CloseAt closes their account at some time.
func (p *Person) CloseAt(at time.Time) { p.set(func() { p.closed = &at }) }

// Reopen is when they sign in again before the account is deleted.
func (p *Person) Reopen() { p.set(func() { p.closed = nil }) }

// ClosedAt is when they closed their account, or nil.
func (p *Person) ClosedAt() *time.Time {
	p.identityx.mu.Lock()
	defer p.identityx.mu.Unlock()
	return p.closed
}

// MustAcceptBy gives them new legal documents to accept, with a deadline.
func (p *Person) MustAcceptBy(deadline time.Time) { p.set(func() { p.legalDue = &deadline }) }

// Delete makes IdentityX forget them. Their tokens still work until they expire.
func (p *Person) Delete() { p.set(func() { delete(p.identityx.people, p.ID) }) }

func (p *Person) set(change func()) {
	p.identityx.mu.Lock()
	defer p.identityx.mu.Unlock()
	change()
}

// actor is how the API shows them.
func (p *Person) actor() idx.Actor {
	return idx.Actor{
		ID: p.ID, ProjectID: &p.identityx.ProjectID, Email: &p.Email, Type: idx.HumanActorType, AuthMethod: idx.PasswordAuthMethod,
		VerifiedAt: p.verified, DeactivatedAt: p.closed, CreatedAt: p.created, UpdatedAt: p.created,
	}
}
