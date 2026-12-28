// Package deletion deletes wallets and organizations: off at once, restorable
// for 30 days, then erased.
package deletion

import (
	"context"
	"time"
	"uuid"

	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/gen/jobs"
	"payssage/internal/features/audit_log"
	"payssage/internal/features/notifications"
	"payssage/internal/rules/authz"
	"payssage/models"
)

const keepFor = 30 * 24 * time.Hour // as in db/queries/deletion.sql

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
	Audit *audit_log.Log
	Queue *jobs.Queue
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
	wallet, err := o.DB.GetWalletByID(ctx, walletID)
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
	org, err := o.DB.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	return o.preview(ctx, nil, &organizationID, org.DeletedAt)
}

func (o *Operations) preview(ctx context.Context, walletID, orgID *uuid.UUID, deletedAt *time.Time) (*models.Deletion, error) {
	deletion, err := o.DB.CountContents(ctx, db.CountContentsParams{WalletID: walletID, OrganizationID: orgID})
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
	event := audit_log.Event{Action: models.AuditWalletDeleted, WalletID: &walletID, Target: &walletID}
	err = o.delete(ctx, event, &walletID, nil)
	if err != nil {
		return err
	}
	notifications.Queued(ctx, o.Queue.NotificationWallet(ctx, models.WalletNotice{WalletID: walletID, About: models.NotificationDeleted, Reference: walletID}))
	return nil
}

// DeleteOrganization turns an organization off, and its wallets with it.
func (o *Operations) DeleteOrganization(ctx context.Context, organizationID uuid.UUID) error {
	_, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	org, err := o.DB.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return err
	}
	event := audit_log.Event{Action: models.AuditOrganizationDeleted, OrganizationID: &organizationID, Target: &organizationID}
	err = o.delete(ctx, event, nil, &organizationID)
	if err != nil {
		return err
	}
	members, err := o.DB.ListOrganizationMembers(ctx, organizationID)
	for _, member := range members {
		notifications.Queued(ctx, o.Queue.NotificationPerson(ctx, models.PersonNotice{
			ActorID: member.MemberID, About: models.NotificationDeleted, Reference: organizationID, Again: true,
			Details: models.NotificationDetails{OrganizationID: &organizationID, Name: org.Name},
		}))
	}
	return err
}

func (o *Operations) delete(ctx context.Context, event audit_log.Event, walletID, orgID *uuid.UUID) error {
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		err := o.DB.LockWallets(ctx, db.LockWalletsParams{WalletID: walletID, OrganizationID: orgID})
		if err != nil {
			return err
		}
		contents, err := o.DB.CountContents(ctx, db.CountContentsParams{WalletID: walletID, OrganizationID: orgID})
		if err != nil {
			return err
		}
		if contents.OpenPayments+contents.OpenRefunds > 0 {
			return &errs.PaymentsInProgressError{Payments: int(contents.OpenPayments), Refunds: int(contents.OpenRefunds)}
		}
		return o.setDeleted(ctx, walletID, orgID, new(time.Now()))
	})
}

func (o *Operations) RestoreWallet(ctx context.Context, walletID uuid.UUID) error {
	_, _, err := o.Authz.AnyWallet(ctx, walletID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	return o.restore(ctx, audit_log.Event{Action: models.AuditWalletRestored, WalletID: &walletID, Target: &walletID}, &walletID, nil)
}

func (o *Operations) RestoreOrganization(ctx context.Context, organizationID uuid.UUID) error {
	_, _, err := o.Authz.AnyOrg(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return err
	}
	return o.restore(ctx, audit_log.Event{Action: models.AuditOrganizationRestored, OrganizationID: &organizationID, Target: &organizationID}, nil, &organizationID)
}

func (o *Operations) restore(ctx context.Context, event audit_log.Event, walletID, orgID *uuid.UUID) error {
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.setDeleted(ctx, walletID, orgID, nil)
	})
}

// setDeleted turns a wallet or an organization off, or on again when at is nil.
func (o *Operations) setDeleted(ctx context.Context, walletID, orgID *uuid.UUID, at *time.Time) error {
	if orgID != nil {
		return o.DB.SetOrganizationDeleted(ctx, db.SetOrganizationDeletedParams{ID: *orgID, DeletedAt: at})
	}
	return o.DB.SetWalletDeleted(ctx, db.SetWalletDeletedParams{ID: *walletID, DeletedAt: at})
}
