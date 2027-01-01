package legal_documents_test

import (
	"testing"

	"IdentityX/internal/testsetup/identityxtest"
	"lib/testing/apitest"
)

type LegalDocuments struct{ identityxtest.Suite }

func TestLegalDocuments(t *testing.T) { apitest.Run(t, new(LegalDocuments)) }
