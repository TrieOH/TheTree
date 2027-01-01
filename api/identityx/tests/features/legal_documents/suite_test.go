package legal_documents_test

import (
	"net/url"
	"testing"
	"time"

	"IdentityX/gen/openapi"
	"IdentityX/internal/testsetup/identityxtest"
	"IdentityX/models"
	"lib/testing/apitest"

	"github.com/TrieOH/ts/kit/backend"
	"github.com/TrieOH/ts/kit/testclient"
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

// withGoogle starts the app again, over a Google of the test's. It comes first:
// whoever is signed in still asks the app from before.
func (s *LegalRequired) withGoogle() *identityxtest.Google {
	s.Helper()
	google := identityxtest.StartGoogle(s.T)
	cfg := s.Config()
	cfg.LegalAcceptanceRequired = true
	cfg.OAuthAddresses = google.Addresses()
	s.DeployApp(s.App(cfg))
	return google
}

// signInWithGoogle signs in to a project, as whoever Google says.
func (s *LegalRequired) signInWithGoogle(project models.Project) (models.UserTokensOutput, *testclient.Problem) {
	s.Helper()
	connect, problem := s.Nobody().GetOAuthConnect("google", openapi.GetOAuthConnectParams{ProjectId: &project.ID})
	s.NoProblem(problem)
	page, err := url.Parse(connect.Url)
	if err != nil {
		s.Fatal(err)
	}
	back := openapi.GetOAuthCallbackParams{Code: "code", State: page.Query().Get("state")}
	return s.Nobody().GetOAuthCallback("google", back)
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
