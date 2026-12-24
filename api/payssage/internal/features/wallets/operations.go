package wallets

import (
	"context"
	"errors"
	"log/slog"
	"payssage/errs"
	"payssage/internal/apps"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Wallets ports.WalletRepo
	Orgs    ports.OrganizationRepo
	Apps    *apps.Apps
	Intents ports.IntentRepo
	Sellers ports.SellerRepo
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) CreateWallet(ctx context.Context, payload models.CreateWalletInput) (*models.Wallet, error) {
	ident, err := o.Authz.Person(ctx)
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

	err = o.Authz.Payments(ctx, wallet.ID, models.OrganizationRoleMember)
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

	ident, err := o.Authz.Person(ctx)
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

	if payload.FeeBps > 0 {
		live := *wallet
		live.Sandbox = false
		_, own, err := o.Apps.ForWallet(ctx, &live)
		if err != nil || !own {
			return errs.ErrFeeNeedsCollector
		}
	}
	err = o.Wallets.SetFeeBPS(ctx, wallet.ID, payload.FeeBps)
	if err != nil {
		return err
	}
	audit.Log(ctx, "wallet.fee", slog.String("wallet_id", wallet.ID.String()), slog.Int("from", wallet.FeeBps), slog.Int("to", payload.FeeBps))
	return nil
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

	err = o.Wallets.SetSandboxState(ctx, wallet.ID, payload.Sandbox)
	if err != nil {
		return err
	}
	audit.Log(ctx, "wallet.sandbox", slog.String("wallet_id", wallet.ID.String()), slog.Bool("from", wallet.Sandbox), slog.Bool("to", payload.Sandbox))
	return nil
}

// PreviewSandboxSwitch says what switching the wallet to its other side would
// do, before anyone does it.
func (o *Operations) PreviewSandboxSwitch(ctx context.Context, walletID uuid.UUID) (*models.SandboxSwitch, error) {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	wallet, err := o.Wallets.GetByID(ctx, walletID)
	if err != nil {
		return nil, err
	}
	open, err := o.Intents.CountOpen(ctx, walletID)
	if err != nil {
		return nil, err
	}
	other := *wallet
	other.Sandbox = !wallet.Sandbox
	app, _, err := o.Apps.ForWallet(ctx, &other)
	if err != nil && !errors.Is(err, errs.ErrCollectorNeeded) {
		return nil, err
	}
	sellers, err := o.Sellers.ListByWallet(ctx, walletID, app.AppKey)
	if err != nil {
		return nil, err
	}
	preview := models.SandboxSwitch{Sandbox: !wallet.Sandbox, ChargesForReal: wallet.Sandbox, OpenPayments: open, SellersNotConnected: []uuid.UUID{}}
	for _, seller := range sellers {
		if !seller.Connected {
			preview.SellersNotConnected = append(preview.SellersNotConnected, seller.ID)
		}
	}
	return &preview, nil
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
