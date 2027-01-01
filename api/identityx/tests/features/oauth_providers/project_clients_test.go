package oauth_providers_test

import (
	"IdentityX/gen/errs"
	"IdentityX/gen/openapi"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/types"
)

// A project signs its users in with its own client.

func (s *OAuthProviders) TestAProjectsOwnClient() {
	google := s.WithGoogle(s.Config())
	shop := s.Seed.Project("shop", s.Seed.Person("owner"))
	admin := s.Seed.Person("admin")
	s.Seed.ProjectAdmin(shop, admin)
	google.As("ana", "ana@example.com")

	body := models.CreateOAuthProviderInput{
		Provider: models.GoogleIdentityProvider, ClientID: "shop-client", ClientSecret: "shop-secret", CallbackURL: "https://shop.test/callback",
	}
	_, problem := s.Seed.Person("stranger").CreateProjectOAuthProvider(shop.ID, body)
	s.IsProblem(problem, authz.ErrInsufficientRole)

	client, problem := admin.CreateProjectOAuthProvider(shop.ID, body)
	s.NoProblem(problem)
	s.Equal(client.Enabled, true)
	s.Equal(client.ClientID, "shop-client")
	_, problem = s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	s.Equal(google.Secret(), "shop-secret")

	change := models.UpdateOAuthProviderInput{ClientSecret: new("new-secret")}
	client, problem = admin.UpdateOAuthProvider(client.ID, change)
	s.NoProblem(problem)
	s.Equal(client.ClientID, "shop-client")
	_, problem = s.SignInWithGoogle(shop)
	s.NoProblem(problem)
	s.Equal(google.Secret(), "new-secret")

	// The secret is sealed at rest.
	s.Equal(s.DB.Count(s, `project_oauth_providers WHERE encrypted_client_secret LIKE '%secret%'`), 0)
}

// A blank one would replace what's stored, and nobody could sign in.
func (s *OAuthProviders) TestABlankClientIsRefused() {
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	body := models.CreateOAuthProviderInput{
		Provider: models.GoogleIdentityProvider, ClientID: "shop-client", ClientSecret: "", CallbackURL: "https://shop.test/callback",
	}
	_, problem := owner.CreateProjectOAuthProvider(shop.ID, body)
	s.JSONEqual(problem.Extensions["errors"], `[{"field": "client_secret", "message": "this field is required"}]`)

	body.ClientSecret = "shop-secret"
	client, problem := owner.CreateProjectOAuthProvider(shop.ID, body)
	s.NoProblem(problem)
	blank := models.UpdateOAuthProviderInput{ClientID: new(""), ClientSecret: new(""), CallbackURL: new(types.URL(""))}
	_, problem = owner.UpdateOAuthProvider(client.ID, blank)
	s.JSONEqual(problem.Extensions["errors"], `[
		{"field": "client_id", "message": "must be at least 1 characters long"},
		{"field": "client_secret", "message": "must be at least 1 characters long"},
		{"field": "callback_url", "message": "must be a web address, starting with http:// or https://"}
	]`)
}

// A login page doesn't offer what the project turned off. Whoever already signs
// in with it still does.
func (s *OAuthProviders) TestTurningAProviderOff() {
	google := s.WithGoogle(s.Config())
	owner := s.Seed.Person("owner")
	shop := s.Seed.Project("shop", owner)
	in := openapi.GetOAuthProvidersParams{ProjectId: &shop.ID}
	body := models.CreateOAuthProviderInput{
		Provider: models.GoogleIdentityProvider, ClientID: "shop-client", ClientSecret: "shop-secret", CallbackURL: "https://shop.test/callback",
	}
	client, problem := owner.CreateProjectOAuthProvider(shop.ID, body)
	s.NoProblem(problem)
	offered, problem := s.Nobody().GetOAuthProviders(in)
	s.NoProblem(problem)
	s.Equal(offered, []models.OAuthProviderDiscoveryItem{{Provider: models.GoogleIdentityProvider}})
	google.As("ana", "ana@example.com")
	_, problem = s.SignInWithGoogle(shop)
	s.NoProblem(problem)

	// Turning it off while people are signing in.
	hers, somebodys, late := s.GoToGoogle(shop), s.GoToGoogle(shop), s.GoToGoogle(shop)
	_, problem = owner.DisableOAuthProvider(client.ID)
	s.NoProblem(problem)
	offered, problem = s.Nobody().GetOAuthProviders(in)
	s.NoProblem(problem)
	s.Equal(offered, []models.OAuthProviderDiscoveryItem{})

	_, problem = s.BackFromGoogle(hers)
	s.NoProblem(problem)
	google.As("bia", "bia@example.com")
	_, problem = s.BackFromGoogle(somebodys)
	s.IsProblem(problem, &errs.ProviderDisabledError{Provider: "google"})
	s.Equal(s.DB.Count(s, `actors WHERE email = 'bia@example.com'`), 0)

	problem = owner.DeleteOAuthProvider(client.ID)
	s.NoProblem(problem)
	_, problem = s.BackFromGoogle(late)
	s.IsProblem(problem, &errs.ProviderRemovedError{Provider: "google"})
}
