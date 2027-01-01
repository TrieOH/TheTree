package legal_documents_test

import (
	"testing"

	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/backend"
)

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
