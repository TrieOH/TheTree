package groups

import (
	"context"
	"payssage/internal/authz"
	"payssage/internal/sqlc"
	"payssage/models"
	"uuid"
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListGroups(ctx context.Context, walletID uuid.UUID) ([]models.Group, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListGroups(ctx, walletID)
}

// GetGroup answers a group with its totals, on the side the wallet is on
// unless another is asked for.
func (o *Operations) GetGroup(ctx context.Context, walletID uuid.UUID, groupID string, sandbox *bool) (*models.Group, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	group, err := o.DB.GetGroup(ctx, sqlc.GetGroupParams{WalletID: walletID, ID: groupID})
	if err != nil {
		return nil, err
	}
	if sandbox == nil {
		wallet, err := o.DB.GetWalletByID(ctx, walletID)
		if err != nil {
			return nil, err
		}
		sandbox = &wallet.Sandbox
	}
	group.Totals, err = o.DB.GroupTotals(ctx, sqlc.GroupTotalsParams{WalletID: walletID, GroupID: groupID, Sandbox: *sandbox})
	return group, err
}

func (o *Operations) SaveGroup(ctx context.Context, walletID uuid.UUID, groupID, label string) (*models.Group, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = o.DB.SaveGroup(ctx, sqlc.SaveGroupParams{WalletID: walletID, ID: groupID, Label: &label})
	if err != nil {
		return nil, err
	}
	return o.DB.GetGroup(ctx, sqlc.GetGroupParams{WalletID: walletID, ID: groupID})
}
