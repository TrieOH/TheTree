package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/sessions"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/openapispec"
)

// dataAccessOperations are the only routes that take a data access token,
// which an account of a closed project gets instead of a session
// (sessions.Gate): taking its data and leaving.
var dataAccessOperations = []string{"getMyDataExport", "postDeactivate"}

// dataAccessAuthenticator puts the account a data access token proves in the
// context, or errs.
type dataAccessAuthenticator func(ctx context.Context, token string) (context.Context, error)

// dataAccessOpener checks the token as a session is checked: not for an
// account that was deactivated or banned, nor one whose sessions were ended
// since (a new password, say).
func dataAccessOpener(actionTokens *sessions.ActionTokenManager, sessions *sessions.Manager, queries *db.DB) dataAccessAuthenticator {
	return func(ctx context.Context, token string) (context.Context, error) {
		actorID, provenAt, err := actionTokens.OpenDataAccess(token)
		if err != nil {
			return nil, err
		}
		err = sessions.CheckSessionsNotEnded(ctx, actorID, provenAt)
		if err != nil {
			return nil, err
		}
		actor, err := queries.GetActorByID(ctx, actorID)
		if err != nil {
			return nil, err
		}
		if actor.Type != models.HumanActorType || actor.DeactivatedAt != nil {
			return nil, errs.ErrInvalidToken
		}
		return withCaller(ctx, &models.Identity{
			Sub: models.Subject{
				ID: actor.ID, ProjectID: actor.ProjectID, Email: actor.Email, Type: actor.Type, VerifiedAt: actor.VerifiedAt,
			},
			Cred:        models.Credential{Type: models.TokenCredentialType},
			HasPassword: actor.PasswordHash != nil,
		}), nil
	}
}

// acceptDataAccess lets a data access token into dataAccessOperations, past
// their chain. Everywhere else it stays what it is to the session check, an
// invalid token. A renamed route fails boot.
func acceptDataAccess(chains map[string][]func(http.Handler) http.Handler, authenticate dataAccessAuthenticator) error {
	for _, id := range dataAccessOperations {
		generated := openapispec.GeneratedID(id)
		chain, ok := chains[generated]
		if !ok {
			return fmt.Errorf("data access: operation %q not found in the spec", id)
		}
		chains[generated] = []func(http.Handler) http.Handler{dataAccessOr(chain, authenticate)}
	}
	return nil
}

func dataAccessOr(chain []func(http.Handler) http.Handler, authenticate dataAccessAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		usual := next
		for _, mw := range slices.Backward(chain) {
			usual = mw(usual)
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if ok {
				ctx, err := authenticate(r.Context(), token)
				if err == nil {
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
			usual.ServeHTTP(w, r)
		})
	}
}
