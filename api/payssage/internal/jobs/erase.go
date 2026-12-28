// Package jobs has the jobs that involve several features. A job of one feature
// is in that feature.
package jobs

import (
	"context"
	"errors"
	"uuid"

	"payssage/gen/db"
	"payssage/internal/features/audit_log"
	"payssage/models"

	"github.com/TrieOH/ts/kit/jobs"
)

type Deps struct {
	DB    *db.DB
	Audit *audit_log.Log
	// Sellers ends a wallet's connections at the providers (oauth.Operations).
	Sellers interface {
		LeaveWallet(ctx context.Context, walletID uuid.UUID) error
	}
}

// Eraser erases for good what was deleted 30 days ago, except its audit log.
type Eraser struct{ Deps }

func NewEraser(d Deps) *Eraser { return &Eraser{Deps: d} }

func (e *Eraser) Jobs() jobs.List {
	return jobs.List{jobs.Daily("deletion.erase", e.Erase)}
}

func (e *Eraser) Erase(ctx context.Context) error {
	wallets, err := e.DB.ListWalletsToErase(ctx)
	if err != nil {
		return err
	}
	orgs, err := e.DB.ListOrganizationsToErase(ctx)
	if err != nil {
		return err
	}
	for _, id := range wallets {
		left := e.Sellers.LeaveWallet(ctx, id)
		if left != nil {
			err = errors.Join(err, left) // tried again on the next run
			continue
		}
		err = errors.Join(err, e.erase(ctx, audit_log.Event{Action: models.AuditWalletErased, WalletID: &id, Target: &id}, &id, nil))
	}
	if err != nil {
		return err // an organization can't go before its wallets
	}
	for _, id := range orgs {
		err = errors.Join(err, e.erase(ctx, audit_log.Event{Action: models.AuditOrganizationErased, OrganizationID: &id, Target: &id}, nil, &id))
	}
	return err
}

func (e *Eraser) erase(ctx context.Context, event audit_log.Event, walletID, orgID *uuid.UUID) error {
	return e.DB.WithTx(ctx, func(ctx context.Context) error {
		err := e.Audit.Record(ctx, event) // first, while the wallet still says whose it is
		if err != nil {
			return err
		}
		if orgID != nil {
			err = e.DB.EraseNotifications(ctx, orgID.String())
			if err != nil {
				return err
			}
			return e.DB.EraseOrganization(ctx, *orgID)
		}
		err = e.DB.EraseWalletPayments(ctx, *walletID)
		if err != nil {
			return err
		}
		err = e.DB.EraseNotifications(ctx, walletID.String())
		if err != nil {
			return err
		}
		return e.DB.EraseWallet(ctx, *walletID)
	})
}
