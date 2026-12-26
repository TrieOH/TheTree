package api_keys

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"errors"
	"fmt"
	"lib/apikeys"
	"log/slog"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/cache"
	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

type Deps struct {
	HmacSecret []byte
	DB         *sqlc.DB
	Authz      *authz.Service
	Audit      *audit.Log
}

const (
	// verifiedTTL bounds how long a key can still work after another instance
	// revoked it or banned its actor or project, or after either was
	// deactivated.
	verifiedTTL  = 30 * time.Second
	verifiedSize = 1024
)

type Operations struct {
	Deps

	// verified are the keys looked up lately, by prefix: every request made
	// with one needs it.
	verified *cache.Cache[string, sqlc.GetApiKeyWithActorByPrefixRow]
}

func New(d Deps) *Operations {
	return &Operations{Deps: d, verified: cache.New[string, sqlc.GetApiKeyWithActorByPrefixRow](verifiedSize, verifiedTTL)}
}

func (o *Operations) Authenticate(ctx context.Context, rawKey string) (*models.Identity, error) {
	key, err := o.verify(ctx, rawKey)
	if err != nil {
		return nil, err
	}

	telemetry.Log().DebugContext(ctx, "api key authenticated", slog.String("prefix", key.DisplayPrefix))
	return &models.Identity{
		Sub: models.Subject{
			ID:        key.ActorID,
			ProjectID: key.ActorProjectID,
			Email:     key.ActorEmail,
			Type:      key.ActorType,
			// The app may only trust an email that somebody proved.
			VerifiedAt: key.ActorVerifiedAt,
			Metadata:   key.ActorMetadata,
		},
		Cred: models.Credential{
			ID:   &key.ID,
			Type: models.APIKeyCredentialType,
			Raw:  rawKey,
		},
		HasPassword: key.ActorHasPassword,
	}, nil
}

// KeyProject answers which project a raw API key is a server of, false when
// the key isn't valid or is a user's. That server may name its users' IPs for
// rate limits (httpserver.KeyProject).
func (o *Operations) KeyProject(ctx context.Context, rawKey string) (string, bool) {
	key, err := o.verify(ctx, rawKey)
	if err != nil {
		return "", false // verify logged it
	}
	if key.ActorType == models.HumanActorType {
		return "", false
	}
	return key.ActorProjectID.String(), true
}

// Forget looks every key up again on its next use, after some were stopped.
// Tests of features that stop them may do without it, with a nil o.
func (o *Operations) Forget() {
	if o != nil {
		o.verified.Clear()
	}
}

// verify finds the row and actor of a raw key, and refuses one that is
// malformed, unknown, revoked or expired.
func (o *Operations) verify(ctx context.Context, rawKey string) (*sqlc.GetApiKeyWithActorByPrefixRow, error) {
	parsed, err := apikeys.ParseAPIKey(rawKey)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "api key parse failed", telemetry.Err(err))
		return nil, errs.ErrInvalidAPIKey
	}

	key, err := o.verified.Get(ctx, parsed.DisplayPrefix, func(ctx context.Context) (sqlc.GetApiKeyWithActorByPrefixRow, error) {
		row, err := o.DB.GetApiKeyWithActorByPrefix(ctx, parsed.DisplayPrefix)
		if err != nil {
			return sqlc.GetApiKeyWithActorByPrefixRow{}, err
		}
		return *row, nil
	})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			telemetry.Log().WarnContext(ctx, "api key lookup failed", slog.String("prefix", parsed.DisplayPrefix), telemetry.Err(err))
			return nil, errs.ErrInvalidAPIKey
		}
		telemetry.Log().ErrorContext(ctx, "api key lookup error", slog.String("prefix", parsed.DisplayPrefix), telemetry.Err(err))
		return nil, err
	}

	if !apikeys.VerifyAPIKey(rawKey, key.KeyHash, o.HmacSecret) {
		telemetry.Log().WarnContext(ctx, "api key hmac mismatch", slog.String("prefix", parsed.DisplayPrefix))
		return nil, errs.ErrInvalidAPIKey
	}

	if key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now()) {
		telemetry.Log().WarnContext(ctx, "api key expired", slog.String("prefix", parsed.DisplayPrefix), slog.Time("expires_at", *key.ExpiresAt))
		return nil, errs.ErrAPIKeyExpired
	}
	return &key, nil
}

// CreateAPIKey makes a key that acts as subjectID. Admins and owners of the
// project make them for its services and machines, which make them for its
// users: an admin never holds a key that acts as a person.
func (o *Operations) CreateAPIKey(ctx context.Context, caller *models.Identity, subjectID uuid.UUID, name, env *string, expiresAt *time.Time, projectID uuid.UUID) (*models.CreateAPIKeyResponse, error) {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	forUser, err := o.Authz.CheckProjectBackend(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	subject, err := o.DB.GetProjectActor(ctx, sqlc.GetProjectActorParams{ID: subjectID, ProjectID: &projectID})
	if err != nil {
		return nil, err
	}
	if (subject.Type == models.HumanActorType) != forUser {
		return nil, libauthz.ErrInsufficientRole
	}

	generated, err := apikeys.GenerateAPIKey(project.BrandSlug, deref(env), o.HmacSecret)
	if err != nil {
		return nil, fmt.Errorf("generate api key: %w", err)
	}
	var madeWith *uuid.UUID
	if forUser {
		madeWith = caller.Cred.ID
	}
	event := audit.Event{Action: models.AuditAPIKeyCreated, ProjectID: &projectID}
	var created *models.APIKey
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		if madeWith != nil {
			// A key revoked on another instance is still taken here for
			// verifiedTTL, and must not leave new ones behind.
			_, err := o.DB.HoldApiKey(ctx, *madeWith)
			if errors.Is(err, database.ErrNotFound) {
				return errs.ErrInvalidAPIKey
			}
			if err != nil {
				return err
			}
		}
		var err error
		created, err = o.DB.CreateApiKey(ctx, sqlc.CreateApiKeyParams{
			SubjectID:     subject.ID,
			ProjectID:     &projectID,
			Name:          deref(name),
			DisplayPrefix: generated.DisplayPrefix,
			KeyHash:       generated.Hash,
			CreatedBy:     &caller.Sub.ID,
			CreatedWith:   madeWith,
			ExpiresAt:     expiresAt,
		})
		if err != nil {
			return err
		}
		event.Target = &created.ID
		event.After = audit.Fields{"name": created.Name, "subject_id": created.SubjectID, "expires_at": created.ExpiresAt}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &models.CreateAPIKeyResponse{Key: created, RawKey: generated.Raw}, nil
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// ListAPIKeys lists the project's keys, of subjectID alone when it's given. Its
// services and machines see only the keys of its users.
func (o *Operations) ListAPIKeys(ctx context.Context, projectID uuid.UUID, subjectID *uuid.UUID) ([]models.APIKey, error) {
	_, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	onlyUsers, err := o.Authz.CheckProjectBackend(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListProjectApiKeys(ctx, sqlc.ListProjectApiKeysParams{ProjectID: &projectID, OfUsers: onlyUsers, SubjectID: subjectID})
}

// RevokeAPIKey ends a key that ListAPIKeys shows the caller, for good. With revokeMade,
// the keys made with it end too, for one that leaked.
func (o *Operations) RevokeAPIKey(ctx context.Context, projectID, apiKeyID uuid.UUID, revokeMade *bool) error {
	_, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	onlyUsers, err := o.Authz.CheckProjectBackend(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	event := audit.Event{Action: models.AuditAPIKeyRevoked, Target: &apiKeyID, ProjectID: &projectID}
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		revoked, err := o.DB.RevokeProjectApiKey(ctx, sqlc.RevokeProjectApiKeyParams{ID: apiKeyID, ProjectID: &projectID, OfUsers: onlyUsers})
		if err != nil {
			return err
		}
		event.Before = audit.Fields{"name": revoked.Name, "subject_id": revoked.SubjectID}
		if revokeMade == nil || !*revokeMade {
			return nil
		}
		also, err := o.DB.RevokeApiKeysMadeWith(ctx, &revoked.ID)
		event.After = audit.Fields{"revoked_api_keys": also}
		return err
	})
	if err != nil {
		return err
	}
	o.Forget()
	return nil
}
