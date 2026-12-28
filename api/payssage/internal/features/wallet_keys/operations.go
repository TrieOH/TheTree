package wallet_keys

import (
	"context"
	"log/slog"
	"uuid"

	"lib/apikeys"
	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/internal/features/audit_log"
	"payssage/internal/rules/authz"
	"payssage/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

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

func (o *Operations) CreateWalletKey(ctx context.Context, walletID uuid.UUID, name string, canRefund *bool) (*models.CreatedWalletKey, error) {
	ident, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	generated, err := apikeys.GenerateAPIKey("payssage", "wallet", o.Secret)
	if err != nil {
		return nil, err
	}
	refunds := canRefund != nil && *canRefund
	event := audit_log.Event{Action: models.AuditKeyCreated, WalletID: &walletID, After: audit_log.Fields{"name": name, "can_refund": refunds}}
	var key *models.WalletKey
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		key, err = o.DB.CreateWalletKey(ctx, db.CreateWalletKeyParams{
			WalletID: walletID, Name: name, Prefix: generated.DisplayPrefix, Hash: generated.Hash, CanRefund: refunds, CreatedBy: ident.Sub.ID,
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
	return &models.CreatedWalletKey{WalletKey: *key, Key: generated.Raw}, nil
}

func (o *Operations) ListWalletKeys(ctx context.Context, walletID uuid.UUID) ([]models.WalletKey, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.ListWalletKeys(ctx, walletID)
}

func (o *Operations) UpdateWalletKey(ctx context.Context, walletID, keyID uuid.UUID, canRefund bool) (*models.WalletKey, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	event := audit_log.Event{Action: models.AuditKeyChanged, WalletID: &walletID, Target: &keyID, After: audit_log.Fields{"can_refund": canRefund}}
	var key *models.WalletKey
	err = o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		key, err = o.DB.SetWalletKeyRefunds(ctx, db.SetWalletKeyRefundsParams{WalletID: walletID, ID: keyID, CanRefund: canRefund})
		return err
	})
	return key, err
}

func (o *Operations) RevokeWalletKey(ctx context.Context, walletID, keyID uuid.UUID) error {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	event := audit_log.Event{Action: models.AuditKeyRevoked, WalletID: &walletID, Target: &keyID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.RevokeWalletKey(ctx, db.RevokeWalletKeyParams{WalletID: walletID, ID: keyID})
	})
}

// Authenticate finds the key an app sent. Any key it doesn't know answers the
// same, whatever is wrong with it.
func (o *Operations) Authenticate(ctx context.Context, raw string) (*models.WalletKey, error) {
	parsed, err := apikeys.ParseAPIKey(raw)
	if err != nil {
		return nil, errs.ErrInvalidWalletKey
	}
	key, err := o.DB.GetActiveWalletKey(ctx, parsed.DisplayPrefix)
	if err != nil {
		return nil, err
	}
	if key == nil || !apikeys.VerifyAPIKey(raw, key.Hash, o.Secret) {
		return nil, errs.ErrInvalidWalletKey
	}
	err = o.DB.TouchWalletKey(ctx, key.ID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "wallet key use not recorded", slog.String("key_id", key.ID.String()), telemetry.Err(err))
	}
	return key, nil
}
