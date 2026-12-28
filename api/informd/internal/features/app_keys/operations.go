// Package app_keys is the keys apps use Informd with: making them, taking them
// back, and signing in whoever sends one.
package app_keys

import (
	"context"
	"log/slog"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"
	"lib/apikeys"

	"github.com/TrieOH/ts/kit/telemetry"
)

// maxKeys is how many keys of one place work at a time.
const maxKeys = 20

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	// Secret goes into every key's hash, so a copy of the database can't be
	// used to test guesses.
	Secret []byte
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) create(ctx context.Context, at models.Place, body models.CreateAppKeyInput) (*models.CreatedAppKey, error) {
	caller, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	count, err := o.DB.CountAppKeysAt(ctx, db.CountAppKeysAtParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID})
	if err != nil {
		return nil, err
	}
	if count >= maxKeys {
		return nil, errs.ErrTooManyKeys
	}
	generated, err := apikeys.GenerateAPIKey("informd", "app", o.Secret)
	if err != nil {
		return nil, err
	}
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditKeyCreated, After: audit_log.Fields{"name": body.Name}}))
	var key *models.AppKey
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		key, err = o.DB.CreateAppKey(ctx, db.CreateAppKeyParams{
			OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID,
			Name: body.Name, Prefix: generated.DisplayPrefix, Hash: generated.Hash, CreatedBy: caller.ID,
		})
		if err != nil {
			return err
		}
		event.Target = &key.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &models.CreatedAppKey{AppKey: *key, Key: generated.Raw}, nil
}

func (o *Operations) list(ctx context.Context, at models.Place) ([]models.AppKey, error) {
	_, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListAppKeysAt(ctx, db.ListAppKeysAtParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID})
}

func (o *Operations) RevokeKey(ctx context.Context, keyID uuid.UUID) error {
	key, err := o.DB.GetAppKey(ctx, keyID)
	if err != nil {
		return err
	}
	at := key.Place()
	_, err = o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return err
	}
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditKeyRevoked, Target: &keyID, After: audit_log.Fields{"name": key.Name}}))
	return o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		return o.DB.RevokeAppKey(ctx, keyID)
	})
}

// Authenticate finds the key an app sent. Any key it doesn't know answers the
// same, whatever is wrong with it.
func (o *Operations) Authenticate(ctx context.Context, raw string) (*models.AppKey, error) {
	parsed, err := apikeys.ParseAPIKey(raw)
	if err != nil {
		return nil, errs.ErrInvalidAppKey
	}
	key, err := o.DB.GetActiveAppKey(ctx, parsed.DisplayPrefix)
	if err != nil {
		return nil, err
	}
	if key == nil || !apikeys.VerifyAPIKey(raw, key.Hash, o.Secret) {
		return nil, errs.ErrInvalidAppKey
	}
	err = o.DB.TouchAppKey(ctx, key.ID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "app key use not recorded", slog.String("key_id", key.ID.String()), telemetry.Err(err))
	}
	return key, nil
}
