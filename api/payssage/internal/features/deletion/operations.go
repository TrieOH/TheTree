// Package deletion deletes wallets and organizations: off at once, restorable
// for 30 days, then erased.
package deletion

import (
	"context"
	"errors"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/notify"
	"payssage/models"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

const keepFor = 30 * 24 * time.Hour // as in db/queries/deletion.sql

type Deps struct {
	Deletion ports.DeletionRepo
	Wallets  ports.WalletRepo
	Orgs     ports.OrganizationRepo
	Authz    *authz.Service
	Tx       database.TxRunner
	Audit    *audit.Log
	Jobs     libjobs.Enqueuer
	// Sellers ends a wallet's connections at the providers (oauth.Operations).
	Sellers interface {
		LeaveWallet(ctx context.Context, walletID uuid.UUID) error
	}
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// PreviewWalletDeletion says what would be erased and when, or what will be if
// it is deleted already.
func (o *Operations) PreviewWalletDeletion(ctx context.Context, walletID uuid.UUID) (*models.Deletion, error) {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}
	wallet, err := o.Wallets.GetByID(ctx, walletID)
	if err != nil {
		return nil, err
	}
	return o.preview(ctx, &walletID, nil, wallet.DeletedAt)
}

func (o *Operations) PreviewOrganizationDeletion(ctx context.Context, organizationID uuid.UUID) (*models.Deletion, error) {
	_, _, err := o.Authz.AnyOrg(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}
	org, err := o.Orgs.GetByID(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	return o.preview(ctx, nil, &organizationID, org.DeletedAt)
}

func (o *Operations) preview(ctx context.Context, walletID, orgID *uuid.UUID, deletedAt *time.Time) (*models.Deletion, error) {
	deletion, err := o.Deletion.Count(ctx, walletID, orgID)
	if err != nil {
		return nil, err
	}
	from := time.Now()
	if deletedAt != nil {
		from = *deletedAt
	}
	deletion.ErasedAt = from.Add(keepFor)
	return deletion, nil
}

// DeleteWallet turns a wallet off. The provider stays connected, so late
// refunds and disputes are still recorded.
func (o *Operations) DeleteWallet(ctx context.Context, walletID uuid.UUID) error {
	_, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	event := audit.Event{Action: models.AuditWalletDeleted, WalletID: &walletID, Target: &walletID}
	err = o.delete(ctx, event, &walletID, nil)
	if err != nil {
		return err
	}
	notify.Enqueue(ctx, o.Jobs, notify.WalletArgs{WalletID: walletID, About: models.NotificationDeleted, Reference: walletID})
	return nil
}

// DeleteOrganization turns an organization off, and its wallets with it.
func (o *Operations) DeleteOrganization(ctx context.Context, organizationID uuid.UUID) error {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	org, err := o.Orgs.GetByID(ctx, organizationID)
	if err != nil {
		return err
	}
	event := audit.Event{Action: models.AuditOrganizationDeleted, OrganizationID: &organizationID, Target: &organizationID}
	err = o.delete(ctx, event, nil, &organizationID)
	if err != nil {
		return err
	}
	members, err := o.Orgs.ListMembers(ctx, organizationID)
	for _, member := range members {
		notify.Enqueue(ctx, o.Jobs, notify.PersonArgs{
			ActorID: member.MemberID, About: models.NotificationDeleted, Reference: organizationID, Again: true,
			Details: models.NotificationDetails{OrganizationID: &organizationID, Name: org.Name},
		})
	}
	return err
}

func (o *Operations) delete(ctx context.Context, event audit.Event, walletID, orgID *uuid.UUID) error {
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Deletion.Lock(ctx, walletID, orgID)
		if err != nil {
			return err
		}
		contents, err := o.Deletion.Count(ctx, walletID, orgID)
		if err != nil {
			return err
		}
		if contents.OpenPayments+contents.OpenRefunds > 0 {
			return &errs.PaymentsInProgressError{Payments: int(contents.OpenPayments), Refunds: int(contents.OpenRefunds)}
		}
		err = o.Deletion.SetDeleted(ctx, walletID, orgID, new(time.Now()))
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}

func (o *Operations) RestoreWallet(ctx context.Context, walletID uuid.UUID) error {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	return o.restore(ctx, audit.Event{Action: models.AuditWalletRestored, WalletID: &walletID, Target: &walletID}, &walletID, nil)
}

func (o *Operations) RestoreOrganization(ctx context.Context, organizationID uuid.UUID) error {
	_, _, err := o.Authz.AnyOrg(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	return o.restore(ctx, audit.Event{Action: models.AuditOrganizationRestored, OrganizationID: &organizationID, Target: &organizationID}, nil, &organizationID)
}

func (o *Operations) restore(ctx context.Context, event audit.Event, walletID, orgID *uuid.UUID) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Deletion.SetDeleted(ctx, walletID, orgID, nil)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
}

// EraseArgs erases what was deleted 30 days ago, except its audit log.
type EraseArgs struct{}

func (EraseArgs) Kind() string { return "deletion.erase" }

func (o *Operations) Erase(ctx context.Context, _ EraseArgs) error {
	wallets, orgs, err := o.Deletion.ListExpired(ctx)
	for _, id := range wallets {
		left := o.Sellers.LeaveWallet(ctx, id)
		if left != nil {
			err = errors.Join(err, left) // tried again on the next run
			continue
		}
		err = errors.Join(err, o.erase(ctx, audit.Event{Action: models.AuditWalletErased, WalletID: &id, Target: &id}, &id, nil))
	}
	if err != nil {
		return err // an organization can't go before its wallets
	}
	for _, id := range orgs {
		err = errors.Join(err, o.erase(ctx, audit.Event{Action: models.AuditOrganizationErased, OrganizationID: &id, Target: &id}, nil, &id))
	}
	return err
}

func (o *Operations) erase(ctx context.Context, event audit.Event, walletID, orgID *uuid.UUID) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Audit.Record(ctx, event) // first, while the wallet still says whose it is
		if err != nil {
			return err
		}
		return o.Deletion.Erase(ctx, walletID, orgID)
	})
}
