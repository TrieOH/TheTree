package legal_documents_test

import (
	"testing"
	"time"

	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/backend"
)

const day = 24 * time.Hour

type LegalDocuments struct{ identityxtest.Suite }

func TestLegalDocuments(t *testing.T) { apitest.Run(t, new(LegalDocuments)) }

// LegalRequired is with the switch on: who doesn't accept is held.
type LegalRequired struct{ identityxtest.Suite }

func TestLegalRequired(t *testing.T) { apitest.Run(t, new(LegalRequired)) }

func (s *LegalRequired) Backend() backend.App {
	cfg := s.Config()
	cfg.LegalAcceptanceRequired = true
	return s.App(cfg)
}

func (s *LegalRequired) withGoogle() *identityxtest.Google {
	s.Helper()
	cfg := s.Config()
	cfg.LegalAcceptanceRequired = true
	return s.WithGoogle(cfg)
}

// NothingPublished is a platform whose documents are still drafts, with the
// switch on.
type NothingPublished struct{ identityxtest.Suite }

func TestNothingPublished(t *testing.T) { apitest.Run(t, new(NothingPublished)) }

func (s *NothingPublished) Backend() backend.App {
	cfg := s.Config()
	cfg.LegalAcceptanceRequired = true
	cfg.LegalDocuments = release(draft("1.0"))
	return s.App(cfg)
}
