package moderation_test

import (
	"testing"
	"time"

	"IdentityX/gen/client"
	"IdentityX/gen/errs"
	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/backend"
)

const day = 24 * time.Hour

// why is the reason of every ban.
var why = client.BanRequest{Reason: "Broke the rules."}

// banned is the answer to who was banned, from a place without a support email.
var banned = &errs.AccountBannedError{Reason: why.Reason, ContactEmail: "contact@idx.test"}

type Moderation struct{ identityxtest.Suite }

func TestModeration(t *testing.T) { apitest.Run(t, new(Moderation)) }

// LegalRequired is with the switch on: who doesn't accept is held.
type LegalRequired struct{ identityxtest.Suite }

func TestLegalRequired(t *testing.T) { apitest.Run(t, new(LegalRequired)) }

func (s *LegalRequired) Backend() backend.App {
	cfg := s.Config()
	cfg.LegalAcceptanceRequired = true
	return s.App(cfg)
}

// emailed checks that one email was sent since the last time, to who and about
// what.
func (s *Moderation) emailed(who *identityxtest.Person, subject string, says ...string) {
	s.Helper()
	s.Jobs.Work(s)
	email := s.Mail.One(s)
	s.Equal(email.IsTo(who.Name+"@example.com"), true)
	s.Equal(email.Subject, subject)
	for _, text := range says {
		if !email.Contains(text) {
			s.Fatalf("no %q in %s", text, email.Text)
		}
	}
	s.Mail.Clean(s)
}
