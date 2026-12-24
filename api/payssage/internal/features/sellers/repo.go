package sellers

import (
	"cmp"
	"context"
	"encoding/json"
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

var _ ports.SellerRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrSellerNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

// mapSeller reads a seller as seen from one side.
func mapSeller(sandbox bool) func(sqlc.GetSellerRow) models.Seller {
	return func(src sqlc.GetSellerRow) models.Seller {
		seller := models.Seller{
			ID:               src.Seller.ID,
			WalletID:         src.Seller.WalletID,
			Provider:         src.Seller.Provider,
			CreatedAt:        src.Seller.CreatedAt,
			Sandbox:          sandbox,
			ProviderUserID:   *cmp.Or(src.ProviderUserID, new("")),
			Credentials:      json.RawMessage(`{}`),
			RevokedAt:        src.RevokedAt,
			ConnectedLive:    src.Live,
			ConnectedSandbox: src.Test,
		}
		if src.Credentials != nil {
			seller.Credentials = *src.Credentials
		}
		return seller
	}
}

func (repo *Repo) Connect(ctx context.Context, seller models.Seller) (*models.Seller, error) {
	if seller.ID == uuid.Nil() {
		created, err := repo.db(ctx).CreateSeller(ctx, sqlc.CreateSellerParams{WalletID: seller.WalletID, Provider: seller.Provider})
		if err != nil {
			return nil, repo.dbe(err)
		}
		seller.ID = created.ID
	}
	err := repo.db(ctx).SaveSellerConnection(ctx, sqlc.SaveSellerConnectionParams{
		SellerID: seller.ID, Sandbox: seller.Sandbox, WalletID: seller.WalletID,
		ProviderUserID: seller.ProviderUserID, Credentials: seller.Credentials,
	})
	if err != nil {
		return nil, repo.dbe(err)
	}
	return repo.GetByID(ctx, seller.ID, seller.Sandbox)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID, sandbox bool) (*models.Seller, error) {
	row, err := repo.db(ctx).GetSeller(ctx, sqlc.GetSellerParams{ID: id, Sandbox: sandbox})
	return database.One(row, err, repo.dbe, mapSeller(sandbox))
}

func (repo *Repo) ListByWallet(ctx context.Context, walletID uuid.UUID, sandbox bool) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListSellersByWallet(ctx, sqlc.ListSellersByWalletParams{WalletID: walletID, Sandbox: sandbox})
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListSellersByWalletRow) models.Seller {
		return mapSeller(sandbox)(sqlc.GetSellerRow(row))
	})
}

func (repo *Repo) ListActiveByProviderUserID(ctx context.Context, provider string, sandbox bool, providerUserID string) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListActiveSellersByProviderUserID(ctx, sqlc.ListActiveSellersByProviderUserIDParams{
		Provider: provider, Sandbox: sandbox, ProviderUserID: providerUserID,
	})
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListActiveSellersByProviderUserIDRow) models.Seller {
		return mapSeller(sandbox)(sqlc.GetSellerRow{
			Seller: row.Seller, ProviderUserID: &row.ProviderUserID, Credentials: &row.Credentials, Live: !sandbox, Test: sandbox,
		})
	})
}

func (repo *Repo) ListPlain(ctx context.Context) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListPlainSellers(ctx)
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListPlainSellersRow) models.Seller {
		return mapSeller(row.Sandbox)(sqlc.GetSellerRow{
			Seller: row.Seller, ProviderUserID: &row.ProviderUserID, Credentials: &row.Credentials,
		})
	})
}

func (repo *Repo) ReplaceCredentials(ctx context.Context, id uuid.UUID, sandbox bool, old, credentials json.RawMessage) (bool, error) {
	n, err := repo.db(ctx).ReplaceSellerCredentials(ctx, sqlc.ReplaceSellerCredentialsParams{
		SellerID:       id,
		Sandbox:        sandbox,
		Credentials:    credentials,
		OldCredentials: old,
	})
	if err != nil {
		return false, repo.dbe(err)
	}
	return n == 1, nil
}

func (repo *Repo) Revoke(ctx context.Context, id uuid.UUID, sandbox bool) error {
	return repo.dbe(repo.db(ctx).RevokeSeller(ctx, sqlc.RevokeSellerParams{SellerID: id, Sandbox: sandbox}))
}
