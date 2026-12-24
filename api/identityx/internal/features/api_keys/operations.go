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
	Tx         database.TxRunner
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
			Metadata:  key.ActorMetadata,
		},
		Cred: models.Credential{
			ID:   &key.ID,
			Type: models.APIKeyCredentialType,
			Raw:  rawKey,
		},
		HasPassword: key.ActorHasPassword,
	}, nil
}

// KeyProject answers which project a raw API key belongs to, false when the
// key isn't valid. That project's server may name its users' IPs for rate
// limits (httpserver.KeyProject).
func (o *Operations) KeyProject(ctx context.Context, rawKey string) (string, bool) {
	key, err := o.verify(ctx, rawKey)
	if err != nil {
		return "", false // verify logged it
	}
	project := key.ProjectID
	if project == nil {
		project = key.ActorProjectID // a key from before api_keys.project_id
	}
	if project == nil {
		return "", false
	}
	return project.String(), true
}

// Forget looks every key up again on its next use, after a ban stopped some.
func (o *Operations) Forget() { o.verified.Clear() }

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

func (o *Operations) CreateAPIKey(ctx context.Context, caller *models.Identity, subjectID *uuid.UUID, name, env *string, expiresAt *time.Time, projectID uuid.UUID) (*models.CreateAPIKeyResponse, error) {
	project, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}

	subject := caller.Sub.ID
	if subjectID != nil && *subjectID != caller.Sub.ID {
		err = o.requireKeySubject(ctx, *subjectID, projectID)
		if err != nil {
			return nil, err
		}
		subject = *subjectID
	}

	generated, err := apikeys.GenerateAPIKey(project.BrandSlug, deref(env), o.HmacSecret)
	if err != nil {
		return nil, fmt.Errorf("generate api key: %w", err)
	}
	var created *models.APIKey
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		created, err = o.DB.CreateApiKey(ctx, sqlc.CreateApiKeyParams{
			SubjectID:     subject,
			ProjectID:     &projectID,
			Name:          deref(name),
			DisplayPrefix: generated.DisplayPrefix,
			KeyHash:       generated.Hash,
			CreatedBy:     &caller.Sub.ID,
			ExpiresAt:     expiresAt,
		})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action:    models.AuditAPIKeyCreated,
			Target:    &created.ID,
			ProjectID: &projectID,
			After:     audit.Fields{"name": created.Name, "subject_id": created.SubjectID, "expires_at": created.ExpiresAt},
		})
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

func (o *Operations) ListAPIKeys(ctx context.Context, projectID uuid.UUID) ([]models.APIKey, error) {
	_, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListProjectApiKeys(ctx, &projectID)
}

func (o *Operations) RevokeAPIKey(ctx context.Context, projectID, apiKeyID uuid.UUID) error {
	_, err := o.DB.GetProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	var revoked *models.APIKey
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		revoked, err = o.DB.RevokeProjectApiKey(ctx, sqlc.RevokeProjectApiKeyParams{ID: apiKeyID, ProjectID: &projectID})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action:    models.AuditAPIKeyRevoked,
			Target:    &revoked.ID,
			ProjectID: &projectID,
			Before:    audit.Fields{"name": revoked.Name, "subject_id": revoked.SubjectID},
		})
	})
	if err != nil {
		return err
	}
	o.verified.Delete(revoked.DisplayPrefix)
	return nil
}

// requireKeySubject limits whom a key can be minted for besides the caller:
// a service or machine actor of the same project. A key acts as its subject,
// so minting one for anyone else (a platform admin, a human, an actor of
// another project) would let the caller act as them.
func (o *Operations) requireKeySubject(ctx context.Context, subjectID, projectID uuid.UUID) error {
	subject, err := o.DB.GetActorByID(ctx, subjectID)
	if err != nil {
		return err
	}
	if subject.ProjectID == nil || *subject.ProjectID != projectID {
		return errs.ErrActorOutsideProject
	}
	if subject.Type == models.HumanActorType {
		return libauthz.ErrInsufficientRole
	}
	return nil
}
