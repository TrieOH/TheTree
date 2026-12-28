package sessions

import (
	"context"

	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Authenticate puts the caller an access token proves in the context.
func (m *Manager) Authenticate(ctx context.Context, token string) (context.Context, error) {
	claims := &models.AccessClaims{}
	err := m.Verify(ctx, token, claims)
	if err != nil {
		return nil, err
	}
	return models.WithAccessToken(WithCaller(ctx, &models.Identity{
		Sub:                   models.SubjectFromAccessSub(&claims.Sub),
		Cred:                  models.Credential{Type: models.TokenCredentialType},
		HasPassword:           !claims.Sub.PasswordSetupRequired,
		PasswordSetupRequired: claims.Sub.PasswordSetupRequired,
		LegalAcceptanceDue:    claims.Sub.LegalAcceptanceDue,
	}), token), nil
}

// WithCaller puts who is calling in the context, and on the request's trace.
func WithCaller(ctx context.Context, ident *models.Identity) context.Context {
	project := ""
	if ident.Sub.ProjectID != nil {
		project = ident.Sub.ProjectID.String()
	}
	telemetry.Caller(ctx, ident.Sub.ID.String(), project, string(ident.Cred.Type))
	return models.WithIdentity(ctx, ident)
}

// Authenticators are the two ways to say who is calling: an access token, and
// an API key, which keys knows (api_keys.Operations).
func Authenticators(manager *Manager, keys interface {
	Authenticate(ctx context.Context, rawKey string) (*models.Identity, error)
},
) httpserver.Authenticators {
	return httpserver.Authenticators{
		JWT: manager.Authenticate,
		APIKey: func(ctx context.Context, rawKey string) (context.Context, error) {
			caller, err := keys.Authenticate(ctx, rawKey)
			if err != nil {
				return nil, err
			}
			return WithCaller(ctx, caller), nil
		},
	}
}
