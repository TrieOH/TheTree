package groups

import (
	"context"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"uuid"
)

type Deps struct {
	Groups  ports.GroupRepo
	Wallets ports.WalletRepo
	Authz   *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListGroups(ctx context.Context, walletID uuid.UUID) ([]models.Group, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	return o.Groups.List(ctx, walletID)
}

// GetGroup answers a group with its totals, on the side the wallet is on
// unless another is asked for.
func (o *Operations) GetGroup(ctx context.Context, walletID uuid.UUID, groupID string, sandbox *bool) (*models.Group, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	group, err := o.Groups.Get(ctx, walletID, groupID)
	if err != nil {
		return nil, err
	}
	if sandbox == nil {
		wallet, err := o.Wallets.GetByID(ctx, walletID)
		if err != nil {
			return nil, err
		}
		sandbox = &wallet.Sandbox
	}
	group.Totals, err = o.Groups.Totals(ctx, walletID, groupID, *sandbox)
	return group, err
}

func (o *Operations) SaveGroup(ctx context.Context, walletID uuid.UUID, groupID, label string) (*models.Group, error) {
	err := o.Authz.Payments(ctx, walletID, models.OrganizationRoleAdmin)
	if err != nil {
		return nil, err
	}
	err = o.Groups.Save(ctx, walletID, models.GroupRef{ID: groupID, Label: &label})
	if err != nil {
		return nil, err
	}
	return o.Groups.Get(ctx, walletID, groupID)
}
