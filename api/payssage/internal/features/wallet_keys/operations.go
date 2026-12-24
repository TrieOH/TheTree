package wallet_keys

import (
	"context"
	"errors"
	"lib/apikeys"
	"log/slog"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Tx    database.TxRunner
	Audit *audit.Log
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
	event := audit.Event{Action: models.AuditKeyCreated, WalletID: &walletID, After: audit.Fields{"name": name, "can_refund": refunds}}
	var key *models.WalletKey
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		key, err = o.DB.CreateWalletKey(ctx, sqlc.CreateWalletKeyParams{
			WalletID: walletID, Name: name, Prefix: generated.DisplayPrefix, Hash: generated.Hash, CanRefund: refunds, CreatedBy: ident.Sub.ID,
		})
		if err != nil {
			return err
		}
		event.Target = &key.ID
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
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
	event := audit.Event{Action: models.AuditKeyChanged, WalletID: &walletID, Target: &keyID, After: audit.Fields{"can_refund": canRefund}}
	var key *models.WalletKey
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		key, err = o.DB.SetWalletKeyRefunds(ctx, sqlc.SetWalletKeyRefundsParams{WalletID: walletID, ID: keyID, CanRefund: canRefund})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return key, err
}

func (o *Operations) RevokeWalletKey(ctx context.Context, walletID, keyID uuid.UUID) error {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}
	event := audit.Event{Action: models.AuditKeyRevoked, WalletID: &walletID, Target: &keyID}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.RevokeWalletKey(ctx, sqlc.RevokeWalletKeyParams{WalletID: walletID, ID: keyID})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}

// Authenticate finds the key an app sent. Any key it doesn't know answers the
// same, whatever is wrong with it.
func (o *Operations) Authenticate(ctx context.Context, raw string) (*models.WalletKey, error) {
	parsed, err := apikeys.ParseAPIKey(raw)
	if err != nil {
		return nil, errs.ErrInvalidWalletKey
	}
	key, err := o.DB.GetActiveWalletKey(ctx, parsed.DisplayPrefix)
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrInvalidWalletKey
	}
	if err != nil {
		return nil, err
	}
	if !apikeys.VerifyAPIKey(raw, key.Hash, o.Secret) {
		return nil, errs.ErrInvalidWalletKey
	}
	err = o.DB.TouchWalletKey(ctx, key.ID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "wallet key use not recorded", slog.String("key_id", key.ID.String()), telemetry.Err(err))
	}
	return key, nil
}
