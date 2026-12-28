package app

import (
	"context"

	"IdentityX/internal/features/api_keys"
	"IdentityX/internal/features/sessions"
	"IdentityX/internal/rules/authz"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/telemetry"
)

func authPrimitives(auths httpserver.Authenticators, authzSvc *authz.Service) httpserver.Primitives {
	p := auths.Primitives()
	p.Scopes = authzSvc.ScopeCheckers()
	return p
}

func authenticators(tokensMgr *sessions.Manager, apiKeys *api_keys.Operations) httpserver.Authenticators {
	jwtAuth := func(ctx context.Context, token string) (context.Context, error) {
		claims := &models.AccessClaims{}
		err := tokensMgr.Verify(ctx, token, claims)
		if err != nil {
			return nil, err
		}
		identity := &models.Identity{
			Sub: models.SubjectFromAccessSub(&claims.Sub),
			Cred: models.Credential{
				Type: models.TokenCredentialType,
			},
			HasPassword:           !claims.Sub.PasswordSetupRequired,
			PasswordSetupRequired: claims.Sub.PasswordSetupRequired,
			LegalAcceptanceDue:    claims.Sub.LegalAcceptanceDue,
		}
		return models.WithAccessToken(withCaller(ctx, identity), token), nil
	}

	apiKeyAuth := func(ctx context.Context, rawKey string) (context.Context, error) {
		identity, err := apiKeys.Authenticate(ctx, rawKey)
		if err != nil {
			return nil, err
		}
		return withCaller(ctx, identity), nil
	}
	return httpserver.Authenticators{JWT: jwtAuth, APIKey: apiKeyAuth}
}

func withCaller(ctx context.Context, ident *models.Identity) context.Context {
	project := ""
	if ident.Sub.ProjectID != nil {
		project = ident.Sub.ProjectID.String()
	}
	telemetry.Caller(ctx, ident.Sub.ID.String(), project, string(ident.Cred.Type))
	return models.WithIdentity(ctx, ident)
}
