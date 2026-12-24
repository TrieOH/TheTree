package wallets

import (
	"context"
	"payssage/errs"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	Wallets    ports.WalletRepo
	Orgs       ports.OrganizationRepo
	Collectors ports.CollectorRepo
	Authz      *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) BindCollector(ctx context.Context, walletID, collectorID uuid.UUID) error {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	wallet, err := o.Wallets.GetByID(ctx, walletID)
	if err != nil {
		return err
	}

	if wallet.OrganizationID != nil {
		org, err := o.Orgs.GetByID(ctx, *wallet.OrganizationID)
		if err != nil {
			return err
		}
		_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
		if err != nil {
			return err
		}
	} else if wallet.OwnerID != ident.Sub.ID {
		return errs.ErrNotResourceOwner
	}

	collector, err := o.Collectors.GetByID(ctx, collectorID)
	if err != nil {
		return err
	}
	// Someone else's collector answers like a missing one, so its ID can't be
	// checked for.
	if !sameAccount(wallet, collector) {
		return errs.ErrCollectorNotFound
	}
	if collector.RevokedAt != nil {
		return errs.ErrCollectorRevoked
	}

	bound, err := o.Wallets.BindCollector(ctx, walletID, collectorID)
	if err != nil {
		return err
	}
	if !bound {
		return errs.ErrWalletHasCollector
	}
	return nil
}

// sameAccount reports whether a wallet and a collector belong to the same
// organization, or are both personal ones of the same person.
func sameAccount(wallet *models.Wallet, collector *models.Collector) bool {
	if wallet.OrganizationID == nil || collector.OrganizationID == nil {
		return wallet.OrganizationID == nil && collector.OrganizationID == nil && wallet.OwnerID == collector.OwnerID
	}
	return *wallet.OrganizationID == *collector.OrganizationID
}

func (o *Operations) CreateWallet(ctx context.Context, payload models.CreateWalletInput) (*models.Wallet, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	var org *models.Organization
	if payload.OrganizationID != nil {
		org, err = o.Orgs.GetByID(ctx, *payload.OrganizationID)
		if err != nil {
			return nil, err
		}
		_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
		if err != nil {
			return nil, err
		}
	}

	ownerID := ident.Sub.ID
	var orgID *uuid.UUID
	if org != nil {
		ownerID = org.OwnerID
		orgID = &org.ID
	}

	wallet := models.Wallet{
		OwnerID:        ownerID,
		OrganizationID: orgID,
		Name:           payload.Name,
		Sandbox:        false,
		FeeBps:         0,
	}

	return o.Wallets.Create(ctx, wallet)
}

func (o *Operations) GetWallet(ctx context.Context, walletID uuid.UUID) (*models.Wallet, error) {
	wallet, err := o.Wallets.GetByID(ctx, walletID)
	if err != nil {
		return nil, err
	}

	_, err = o.Authz.Wallet(ctx, wallet.ID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}

	return wallet, nil
}

// ListWallets lists an organization's wallets when organizationID is set, and
// otherwise the caller's own.
func (o *Operations) ListWallets(ctx context.Context, organizationID *uuid.UUID) ([]models.Wallet, error) {
	if organizationID != nil {
		org, err := o.Orgs.GetByID(ctx, *organizationID)
		if err != nil {
			return nil, err
		}
		_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleMember)
		if err != nil {
			return nil, err
		}
		return o.Wallets.ListFromOrg(ctx, org.ID)
	}

	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	return o.Wallets.List(ctx, ident.Sub.ID)
}

func (o *Operations) SetWalletFee(ctx context.Context, payload models.SetFeeBPSInput) error {
	wallet, err := o.Wallets.GetByID(ctx, payload.WalletID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Wallet(ctx, wallet.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	return o.Wallets.SetFeeBPS(ctx, wallet.ID, payload.FeeBps)
}

func (o *Operations) SetWalletSandbox(ctx context.Context, payload models.SetSandboxInput) error {
	wallet, err := o.Wallets.GetByID(ctx, payload.WalletID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Wallet(ctx, wallet.ID, models.OrganizationRoleAdmin)
	if err != nil {
		return err
	}

	return o.Wallets.SetSandboxState(ctx, wallet.ID, payload.Sandbox)
}

// UpdateWalletSettings changes the settings the request carries.
func (o *Operations) UpdateWalletSettings(ctx context.Context, payload models.UpdateWalletSettingsInput) (*models.Wallet, error) {
	_, err := o.Authz.Wallet(ctx, payload.WalletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	if payload.DefaultDeadlineMinutes == nil {
		return o.Wallets.GetByID(ctx, payload.WalletID)
	}
	minutes := payload.DefaultDeadlineMinutes
	if *minutes == 0 {
		minutes = nil
	}
	return o.Wallets.SetDefaultDeadline(ctx, payload.WalletID, minutes)
}

func (o *Operations) UnbindCollector(ctx context.Context, walletID uuid.UUID) error {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return err
	}

	wallet, err := o.Wallets.GetByID(ctx, walletID)
	if err != nil {
		return err
	}

	if wallet.OrganizationID != nil {
		org, err := o.Orgs.GetByID(ctx, *wallet.OrganizationID)
		if err != nil {
			return err
		}
		_, err = o.Authz.Org(ctx, org.ID, models.OrganizationRoleAdmin)
		if err != nil {
			return err
		}
	} else if wallet.OwnerID != ident.Sub.ID {
		return errs.ErrNotResourceOwner
	}

	return o.Wallets.UnbindCollector(ctx, walletID)
}
