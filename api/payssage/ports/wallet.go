package ports

import (
	"context"
	"payssage/models"
	"uuid"
)

type WalletRepo interface {
	Create(ctx context.Context, toCreate models.Wallet) (*models.Wallet, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Wallet, error)
	GetRole(ctx context.Context, actorID, walletID uuid.UUID) (models.OrganizationRole, error)
	// GetEffectiveRole resolves the caller's role on the wallet (direct owner,
	// or role in its enclosing organization) in one query. Returns
	// errs.ErrWalletNotFound when the wallet does not exist, and an empty role
	// when the caller has no access.
	GetEffectiveRole(ctx context.Context, actorID, walletID uuid.UUID) (models.OrganizationRole, error)
	List(ctx context.Context, ownerID uuid.UUID) ([]models.Wallet, error)
	ListFromOrg(ctx context.Context, orgID uuid.UUID) ([]models.Wallet, error)
	SetSandboxState(ctx context.Context, walletID uuid.UUID, state bool) error
	SetFeeBPS(ctx context.Context, walletID uuid.UUID, feeBPS int) error
	// SetDefaultDeadline takes nil for no default.
	SetDefaultDeadline(ctx context.Context, walletID uuid.UUID, minutes *int) (*models.Wallet, error)
	// BindCollector reports false when the wallet has another collector.
	BindCollector(ctx context.Context, walletID, collectorID uuid.UUID) (bool, error)
	UnbindCollector(ctx context.Context, walletID uuid.UUID) error
}
