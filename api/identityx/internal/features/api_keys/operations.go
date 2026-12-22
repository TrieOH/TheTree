// Package api_keys is the api keys feature: its repo, handlers and
// operations. Build wires it.
package api_keys

import (
	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/models"
	"IdentityX/ports"
	"context"
	"errors"
	"fmt"
	"lib/apikeys"
	"log/slog"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"

	libauthz "github.com/TrieOH/ts/kit/authz"
)

type Deps struct {
	HmacSecret []byte
	Actors     ports.ActorRepo
	APIKeys    ports.APIKeysRepo
	Projects   ports.ProjectRepo
	Authz      *authz.Service
	Audit      *audit.Log
	Tx         database.TxRunner
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// Authenticate resolves a raw API key into the caller's identity: parse,
// prefix lookup, HMAC verification, expiry and actor resolution all happen
// here, behind the same seam the minting side (Create) crosses. The auth
// middleware calls this instead of reaching into the repos, so key
// verification and key minting live in one module.
func (o *Operations) Authenticate(ctx context.Context, rawKey string) (*models.Identity, error) {
	apiKey, actor, err := o.verify(ctx, rawKey)
	if err != nil {
		return nil, err
	}

	telemetry.Log().DebugContext(ctx, "api key authenticated", slog.String("prefix", apiKey.DisplayPrefix))
	return &models.Identity{
		Sub: models.Subject{
			ID:        actor.ID,
			ProjectID: actor.ProjectID,
			Email:     actor.Email,
			Type:      actor.Type,
			Metadata:  actor.Metadata,
		},
		Cred: models.Credential{
			ID:   &apiKey.ID,
			Type: models.APIKeyCredentialType,
			Raw:  rawKey,
		},
		HasPassword: actor.PasswordHash != nil,
	}, nil
}

// KeyProject answers the scope a raw API key belongs to: its project's ID, or
// models.PlatformKeyScope for a platform key. False when the key isn't valid.
// A server with the key may name its users' IPs for that scope's rate limits
// (httpserver.KeyProject).
func (o *Operations) KeyProject(ctx context.Context, rawKey string) (string, bool) {
	apiKey, actor, err := o.verify(ctx, rawKey)
	if err != nil {
		return "", false // verify logged it
	}
	project := apiKey.ProjectID
	if project == nil {
		project = actor.ProjectID // a key from before api_keys.project_id
	}
	switch {
	case project != nil:
		return project.String(), true
	case actor.Type != models.HumanActorType:
		return models.PlatformKeyScope, true
	default:
		// A person's key from before api_keys.project_id. Any customer could
		// have made one, so it doesn't speak for the platform.
		return "", false
	}
}

// verify finds the row and actor of a raw key, and refuses one that is
// malformed, unknown, revoked or expired.
func (o *Operations) verify(ctx context.Context, rawKey string) (*models.APIKey, *models.Actor, error) {
	key, err := apikeys.ParseAPIKey(rawKey)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "api key parse failed", telemetry.Err(err))
		return nil, nil, errs.ErrInvalidAPIKey
	}

	apiKey, actor, err := o.APIKeys.GetWithActorByPrefix(ctx, key.DisplayPrefix)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			telemetry.Log().WarnContext(ctx, "api key lookup failed", slog.String("prefix", key.DisplayPrefix), telemetry.Err(err))
			return nil, nil, errs.ErrInvalidAPIKey
		}
		telemetry.Log().ErrorContext(ctx, "api key lookup error", slog.String("prefix", key.DisplayPrefix), telemetry.Err(err))
		return nil, nil, err
	}

	if !apikeys.VerifyAPIKey(rawKey, apiKey.KeyHash, o.HmacSecret) {
		telemetry.Log().WarnContext(ctx, "api key hmac mismatch", slog.String("prefix", key.DisplayPrefix))
		return nil, nil, errs.ErrInvalidAPIKey
	}

	if apiKey.ExpiresAt != nil && apiKey.ExpiresAt.Before(time.Now()) {
		telemetry.Log().WarnContext(ctx, "api key expired", slog.String("prefix", key.DisplayPrefix), slog.Time("expires_at", *apiKey.ExpiresAt))
		return nil, nil, errs.ErrAPIKeyExpired
	}
	return apiKey, actor, nil
}

// CreateAPIKey mints a key through Create; an omitted name or env is empty.
func (o *Operations) CreateAPIKey(ctx context.Context, subjectID *uuid.UUID, name, env *string, expiresAt *time.Time, projectID uuid.UUID) (*models.CreateAPIKeyResponse, error) {
	key, raw, err := o.Create(ctx, models.CreateAPIKeyInput{
		SubjectID: subjectID,
		Name:      deref(name),
		Env:       deref(env),
		ExpiresAt: expiresAt,
		ProjectID: &projectID,
	})
	if err != nil {
		return nil, err
	}
	return &models.CreateAPIKeyResponse{Key: key, RawKey: raw}, nil
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (o *Operations) Create(ctx context.Context, payload models.CreateAPIKeyInput) (*models.APIKey, string, error) {
	project, err := o.Projects.GetByID(ctx, *payload.ProjectID)
	if err != nil {
		telemetry.Log().InfoContext(ctx, "Create api key", slog.String("project_id", payload.ProjectID.String()))
		return nil, "", err
	}

	created, generated, err := o.createInternal(ctx, *project, payload)
	if err != nil {
		return nil, "", err
	}

	return created, generated.Raw, nil
}

func (o *Operations) ListAPIKeys(ctx context.Context, projectID uuid.UUID) ([]models.APIKey, error) {
	_, err := o.Projects.GetByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	keys, err := o.APIKeys.ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if keys == nil {
		keys = []models.APIKey{}
	}
	return keys, nil
}

func (o *Operations) RevokeAPIKey(ctx context.Context, projectID, apiKeyID uuid.UUID) error {
	_, err := o.Projects.GetByID(ctx, projectID)
	if err != nil {
		return err
	}
	err = o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return err
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		key, err := o.APIKeys.RevokeByProject(ctx, projectID, apiKeyID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, keyRevoked(key, &projectID))
	})
}

// keyCreated is a new key of a project, or of the platform when projectID is
// nil.
func keyCreated(key *models.APIKey, projectID *uuid.UUID) audit.Event {
	return audit.Event{
		Action:    models.AuditAPIKeyCreated,
		Target:    &key.ID,
		ProjectID: projectID,
		After:     audit.Fields{"name": key.Name, "subject_id": key.SubjectID, "expires_at": key.ExpiresAt},
	}
}

// keyRevoked is keyCreated's other end.
func keyRevoked(key *models.APIKey, projectID *uuid.UUID) audit.Event {
	return audit.Event{
		Action:    models.AuditAPIKeyRevoked,
		Target:    &key.ID,
		ProjectID: projectID,
		Before:    audit.Fields{"name": key.Name, "subject_id": key.SubjectID},
	}
}

// CreatePlatformAPIKey mints a key of the platform itself, for a server of
// ours that calls IdentityX for no project, like the IdentityX website. Each
// key gets its own service actor with no role, so it can do no more than a
// new account could.
func (o *Operations) CreatePlatformAPIKey(ctx context.Context, name string, expiresAt *time.Time) (*models.CreateAPIKeyResponse, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	err = o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	generated, err := apikeys.GenerateAPIKey("identityx", models.PlatformKeyScope, o.HmacSecret)
	if err != nil {
		return nil, fmt.Errorf("generate api key: %w", err)
	}
	var created *models.APIKey
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		subject, err := o.Actors.Register(ctx, models.Actor{
			AuthMethod: models.APIKeyAuthMethod,
			Type:       models.ServiceActorType,
			VerifiedAt: new(time.Now()),
		})
		if err != nil {
			return err
		}
		created, err = o.APIKeys.Create(ctx, models.APIKey{
			SubjectID:     subject.ID,
			Name:          name,
			DisplayPrefix: generated.DisplayPrefix,
			KeyHash:       generated.Hash,
			ExpiresAt:     expiresAt,
			CreatedBy:     ident.Sub.ID,
		})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, keyCreated(created, nil))
	})
	if err != nil {
		return nil, err
	}
	return &models.CreateAPIKeyResponse{Key: created, RawKey: generated.Raw}, nil
}

func (o *Operations) ListPlatformAPIKeys(ctx context.Context) ([]models.APIKey, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	keys, err := o.APIKeys.ListPlatform(ctx)
	if err != nil {
		return nil, err
	}
	if keys == nil {
		keys = []models.APIKey{}
	}
	return keys, nil
}

func (o *Operations) RevokePlatformAPIKey(ctx context.Context, apiKeyID uuid.UUID) error {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return err
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		key, err := o.APIKeys.RevokePlatform(ctx, apiKeyID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, keyRevoked(key, nil))
	})
}

// requireKeySubject limits whom a key can be minted for besides the caller:
// a service or machine actor of the same project. A key acts as its subject,
// so minting one for anyone else (a platform admin, a human, an actor of
// another project) would let the caller act as them.
func (o *Operations) requireKeySubject(ctx context.Context, subjectID, projectID uuid.UUID) error {
	subject, err := o.Actors.GetByID(ctx, subjectID)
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

func (o *Operations) createInternal(ctx context.Context, project models.Project, payload models.CreateAPIKeyInput) (*models.APIKey, *apikeys.GeneratedAPIKey, error) {
	ident, err := models.RequireIdentity(ctx)
	if err != nil {
		return nil, nil, err
	}

	// Every mint crosses the Access-check seam, self-bound or not: minting
	// a key for a project demands the caller hold at least admin on it.
	// CheckProject's org fallback already admits org owners with no
	// project_members row, so no legitimate path is lost.
	err = o.Authz.CheckProject(ctx, project.ID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, nil, err
	}

	actorID := ident.Sub.ID
	if payload.SubjectID != nil && *payload.SubjectID != ident.Sub.ID {
		err = o.requireKeySubject(ctx, *payload.SubjectID, project.ID)
		if err != nil {
			return nil, nil, err
		}
		actorID = *payload.SubjectID
	}

	var generated *apikeys.GeneratedAPIKey
	generated, err = apikeys.GenerateAPIKey(project.BrandSlug, payload.Env, o.HmacSecret)
	if err != nil {
		return nil, nil, fmt.Errorf("generate api key: %w", err)
	}

	apiKey := models.APIKey{
		SubjectID:     actorID,
		ProjectID:     &project.ID,
		Name:          payload.Name,
		DisplayPrefix: generated.DisplayPrefix,
		KeyHash:       generated.Hash,
		ExpiresAt:     payload.ExpiresAt,
		CreatedBy:     ident.Sub.ID,
	}

	var created *models.APIKey
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		created, err = o.APIKeys.Create(ctx, apiKey)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, keyCreated(created, &project.ID))
	})
	if err != nil {
		return nil, nil, err
	}

	return created, generated, nil
}
