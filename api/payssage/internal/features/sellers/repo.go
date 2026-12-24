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

// mapSeller reads a seller as seen from one app.
func mapSeller(app models.AppKey) func(sqlc.GetSellerRow) models.Seller {
	return func(src sqlc.GetSellerRow) models.Seller {
		seller := models.Seller{
			ID: src.Seller.ID, WalletID: src.Seller.WalletID, Provider: src.Seller.Provider, CreatedAt: src.Seller.CreatedAt, Paused: src.Seller.Paused,
			Sandbox: app.Sandbox, CollectorID: app.CollectorID, RevokedAt: src.RevokedAt,
			ProviderUserID: *cmp.Or(src.ProviderUserID, new("")), PublicKey: *cmp.Or(src.PublicKey, new("")), Credentials: json.RawMessage(`{}`),
			Ready: src.Ready != nil && *src.Ready, Methods: []models.PaymentMethod{},
		}
		for _, method := range src.Methods {
			seller.Methods = append(seller.Methods, models.PaymentMethod(method))
		}
		seller.Connected = seller.Linked() && seller.Ready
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
	methods := make([]string, 0, len(seller.Methods))
	for _, method := range seller.Methods {
		methods = append(methods, string(method))
	}
	err := repo.db(ctx).SaveSellerConnection(ctx, sqlc.SaveSellerConnectionParams{
		SellerID: seller.ID, Sandbox: seller.Sandbox, CollectorID: seller.CollectorID, WalletID: seller.WalletID,
		ProviderUserID: seller.ProviderUserID, Credentials: seller.Credentials, PublicKey: seller.PublicKey, Ready: seller.Ready, Methods: methods,
	})
	if err != nil {
		return nil, repo.dbe(err)
	}
	return repo.GetByID(ctx, seller.ID, seller.App())
}

func (repo *Repo) FindAccount(ctx context.Context, walletID uuid.UUID, app models.AppKey, providerUserID string) (uuid.UUID, error) {
	id, err := repo.db(ctx).FindSellerAccount(ctx, sqlc.FindSellerAccountParams{
		WalletID: walletID, Sandbox: app.Sandbox, CollectorID: app.CollectorID, ProviderUserID: providerUserID,
	})
	return id, repo.dbe(err)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID, app models.AppKey) (*models.Seller, error) {
	row, err := repo.db(ctx).GetSeller(ctx, sqlc.GetSellerParams{ID: id, Sandbox: app.Sandbox, CollectorID: app.CollectorID})
	return database.One(row, err, repo.dbe, mapSeller(app))
}

func (repo *Repo) ListByWallet(ctx context.Context, walletID uuid.UUID, app models.AppKey) ([]models.Seller, error) {
	return repo.ListByGroup(ctx, walletID, app, nil)
}

func (repo *Repo) ListByGroup(ctx context.Context, walletID uuid.UUID, app models.AppKey, groupID *string) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListSellersByWallet(ctx, sqlc.ListSellersByWalletParams{WalletID: walletID, Sandbox: app.Sandbox, CollectorID: app.CollectorID, GroupID: groupID})
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListSellersByWalletRow) models.Seller {
		return mapSeller(app)(sqlc.GetSellerRow(row))
	})
}

func (repo *Repo) ListActiveByProviderUserID(ctx context.Context, provider string, app models.AppKey, providerUserID string) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListActiveSellersByProviderUserID(ctx, sqlc.ListActiveSellersByProviderUserIDParams{
		Provider: provider, Sandbox: app.Sandbox, CollectorID: app.CollectorID, ProviderUserID: providerUserID,
	})
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListActiveSellersByProviderUserIDRow) models.Seller {
		return mapSeller(app)(sqlc.GetSellerRow{
			Seller: row.Seller, ProviderUserID: &row.ProviderUserID, Credentials: &row.Credentials, Ready: &row.Ready, Methods: row.Methods,
		})
	})
}

func (repo *Repo) ListPlain(ctx context.Context) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListPlainSellers(ctx)
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListPlainSellersRow) models.Seller {
		return mapSeller(models.AppKey{Sandbox: row.Sandbox, CollectorID: row.CollectorID})(sqlc.GetSellerRow{
			Seller: row.Seller, ProviderUserID: &row.ProviderUserID, Credentials: &row.Credentials,
		})
	})
}

func (repo *Repo) ReplaceCredentials(ctx context.Context, id uuid.UUID, app models.AppKey, old, credentials json.RawMessage) (bool, error) {
	n, err := repo.db(ctx).ReplaceSellerCredentials(ctx, sqlc.ReplaceSellerCredentialsParams{
		SellerID: id, Sandbox: app.Sandbox, CollectorID: app.CollectorID, Credentials: credentials, OldCredentials: old,
	})
	if err != nil {
		return false, repo.dbe(err)
	}
	return n == 1, nil
}

func (repo *Repo) Revoke(ctx context.Context, id uuid.UUID, app models.AppKey) error {
	return repo.dbe(repo.db(ctx).RevokeSeller(ctx, sqlc.RevokeSellerParams{SellerID: id, Sandbox: app.Sandbox, CollectorID: app.CollectorID}))
}

func (repo *Repo) SetPaused(ctx context.Context, walletID, id uuid.UUID, paused bool) error {
	_, err := repo.db(ctx).PauseSeller(ctx, sqlc.PauseSellerParams{ID: id, WalletID: walletID, Paused: paused})
	return repo.dbe(err)
}

func (repo *Repo) ListByAccount(ctx context.Context, app models.ProviderApp, sharedClientID, providerUserID string) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListAccountConnections(ctx, sqlc.ListAccountConnectionsParams{
		Provider: app.Provider, Sandbox: app.Sandbox, ProviderUserID: providerUserID, SharedClientID: sharedClientID, ClientID: app.ClientID,
	})
	return database.Many(rows, err, repo.dbe, func(row sqlc.ListAccountConnectionsRow) models.Seller {
		return mapConnection(sqlc.ListWalletConnectionsRow(row))
	})
}

func (repo *Repo) ListConnections(ctx context.Context, walletID uuid.UUID) ([]models.Seller, error) {
	rows, err := repo.db(ctx).ListWalletConnections(ctx, walletID)
	return database.Many(rows, err, repo.dbe, mapConnection)
}

func mapConnection(row sqlc.ListWalletConnectionsRow) models.Seller {
	return mapSeller(models.AppKey{Sandbox: row.Sandbox, CollectorID: row.CollectorID})(sqlc.GetSellerRow{
		Seller: row.Seller, ProviderUserID: &row.ProviderUserID, Credentials: &row.Credentials, Ready: &row.Ready, Methods: row.Methods,
	})
}
