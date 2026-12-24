package collectors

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

var _ ports.CollectorRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:   q,
		dbe: database.NewErrorHandler(errs.ErrCollectorNotFound),
	}
}

func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapCollector(src sqlc.Collector) models.Collector {
	return models.Collector{
		ID: src.ID, WalletID: src.WalletID, Provider: src.Provider, Name: src.Name, ClientID: src.ClientID,
		PublicKey: src.PublicKey, SandboxClientID: src.SandboxClientID, SandboxPublicKey: src.SandboxPublicKey, SandboxSecrets: src.SandboxSecrets,
		Secrets: src.Secrets, Enabled: src.Enabled, CreatedAt: src.CreatedAt,
	}
}

func (repo *Repo) Adopt(ctx context.Context, collectorID uuid.UUID) error {
	err := repo.db(ctx).AdoptSellerConnections(ctx, &collectorID)
	if err != nil {
		return repo.dbe(err)
	}
	return repo.dbe(repo.db(ctx).AdoptIntents(ctx, &collectorID))
}

func (repo *Repo) Create(ctx context.Context, toCreate models.Collector) (*models.Collector, error) {
	row, err := repo.db(ctx).CreateCollector(ctx, sqlc.CreateCollectorParams{
		WalletID: toCreate.WalletID, Provider: toCreate.Provider, Name: toCreate.Name, ClientID: toCreate.ClientID, Secrets: toCreate.Secrets,
		PublicKey: toCreate.PublicKey, SandboxClientID: toCreate.SandboxClientID, SandboxPublicKey: toCreate.SandboxPublicKey, SandboxSecrets: toCreate.SandboxSecrets,
	})
	return database.One(row, err, repo.dbe, mapCollector)
}

func (repo *Repo) Enable(ctx context.Context, collector models.Collector) (*models.Collector, error) {
	err := repo.db(ctx).DisableCollectors(ctx, collector.WalletID)
	if err != nil {
		return nil, repo.dbe(err)
	}
	row, err := repo.db(ctx).EnableCollector(ctx, collector.ID)
	return database.One(row, err, repo.dbe, mapCollector)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Collector, error) {
	row, err := repo.db(ctx).GetCollectorByID(ctx, id)
	return database.One(row, err, repo.dbe, mapCollector)
}

func (repo *Repo) GetEnabled(ctx context.Context, walletID uuid.UUID) (*models.Collector, error) {
	row, err := repo.db(ctx).GetEnabledCollector(ctx, walletID)
	return database.One(row, err, repo.dbe, mapCollector)
}

func (repo *Repo) ListByWallet(ctx context.Context, walletID uuid.UUID) ([]models.Collector, error) {
	rows, err := repo.db(ctx).ListCollectorsByWallet(ctx, walletID)
	return database.Many(rows, err, repo.dbe, mapCollector)
}

func (repo *Repo) Update(ctx context.Context, toUpdate models.Collector) (*models.Collector, error) {
	row, err := repo.db(ctx).UpdateCollector(ctx, sqlc.UpdateCollectorParams{
		ID: toUpdate.ID, Name: toUpdate.Name, Secrets: toUpdate.Secrets, PublicKey: toUpdate.PublicKey,
		SandboxClientID: toUpdate.SandboxClientID, SandboxPublicKey: toUpdate.SandboxPublicKey, SandboxSecrets: toUpdate.SandboxSecrets,
	})
	return database.One(row, err, repo.dbe, mapCollector)
}
