package wallets

import (
	"context"
	"payssage/errs"
	"payssage/internal/sqlc"
	"payssage/models"
	"payssage/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.WalletRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrWalletNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapWallet(src sqlc.Wallet) models.Wallet {
	return models.Wallet{
		ID:                     src.ID,
		OwnerID:                src.OwnerID,
		OrganizationID:         src.OrganizationID,
		Name:                   src.Name,
		Sandbox:                src.Sandbox,
		FeeBps:                 src.FeeBps,
		DeletedAt:              src.DeletedAt,
		CreatedAt:              src.CreatedAt,
		DefaultDeadlineMinutes: src.DefaultDeadlineMinutes,
		DonationsAllowed:       src.DonationsAllowed,
		Notify:                 src.Notify,
		RefundsAllowed:         src.RefundsAllowed,
		CardAttemptLimit:       src.CardAttemptLimit,
	}
}

func (repo *Repo) Create(ctx context.Context, toCreate models.Wallet) (*models.Wallet, error) {
	sqlcWallet, err := repo.db(ctx).CreateWallet(ctx, sqlc.CreateWalletParams{
		OwnerID:        toCreate.OwnerID,
		OrganizationID: toCreate.OrganizationID,
		Name:           toCreate.Name,
		Sandbox:        toCreate.Sandbox,
		FeeBps:         toCreate.FeeBps,
	})
	return database.One(sqlcWallet, err, repo.dbe, mapWallet)
}

func (repo *Repo) GetByID(ctx context.Context, walletID uuid.UUID) (*models.Wallet, error) {
	sqlcWallet, err := repo.db(ctx).GetWalletByID(ctx, walletID)
	return database.One(sqlcWallet, err, repo.dbe, mapWallet)
}

func (repo *Repo) GetAccess(ctx context.Context, actorID, walletID uuid.UUID) (models.Access, error) {
	row, err := repo.db(ctx).GetWalletAccess(ctx, sqlc.GetWalletAccessParams{ActorID: actorID, WalletID: walletID})
	return models.Access{Role: models.OrganizationRole(row.Role), Deleted: row.Deleted}, repo.dbe(err)
}

func (repo *Repo) IsDeleted(ctx context.Context, walletID uuid.UUID) (bool, error) {
	deleted, err := repo.db(ctx).IsWalletDeleted(ctx, walletID)
	return deleted, repo.dbe(err)
}

func (repo *Repo) List(ctx context.Context, ownerID uuid.UUID, deleted bool) ([]models.Wallet, error) {
	sqlcWallets, err := repo.db(ctx).ListWallets(ctx, sqlc.ListWalletsParams{OwnerID: ownerID, Deleted: deleted})
	return database.Many(sqlcWallets, err, repo.dbe, mapWallet)
}

func (repo *Repo) ListFromOrg(ctx context.Context, orgID uuid.UUID, deleted bool) ([]models.Wallet, error) {
	sqlcWallets, err := repo.db(ctx).ListOrgWallets(ctx, sqlc.ListOrgWalletsParams{OrganizationID: &orgID, Deleted: deleted})
	return database.Many(sqlcWallets, err, repo.dbe, mapWallet)
}

func (repo *Repo) UpdateSettings(ctx context.Context, settings models.UpdateWalletSettingsInput) (*models.Wallet, error) {
	sqlcWallet, err := repo.db(ctx).UpdateWalletSettings(ctx, sqlc.UpdateWalletSettingsParams{
		ID: settings.WalletID, Name: settings.Name, FeeBps: settings.FeeBps, RefundsAllowed: settings.RefundsAllowed, DonationsAllowed: settings.DonationsAllowed, Notify: settings.Notify,
		CardAttemptLimit: settings.CardAttemptLimit, DefaultDeadlineMinutes: settings.DefaultDeadlineMinutes,
	})
	return database.One(sqlcWallet, err, repo.dbe, mapWallet)
}

func (repo *Repo) SetSandboxState(ctx context.Context, walletID uuid.UUID, state bool) error {
	err := repo.db(ctx).SetWalletSandboxState(ctx, sqlc.SetWalletSandboxStateParams{
		Sandbox: state,
		ID:      walletID,
	})
	return repo.dbe(err)
}

func (repo *Repo) HandOver(ctx context.Context, walletID, from uuid.UUID, toActor, toOrganization *uuid.UUID) error {
	_, err := repo.db(ctx).HandOverWallet(ctx, sqlc.HandOverWalletParams{ID: walletID, OfferedBy: from, ToActor: toActor, ToOrganization: toOrganization})
	return repo.dbe(err)
}
