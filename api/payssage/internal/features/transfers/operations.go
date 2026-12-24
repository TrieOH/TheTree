package transfers

import (
	"context"
	"errors"
	"payssage/errs"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/internal/notify"
	"payssage/internal/sqlc"
	"payssage/models"
	"time"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

const offerTTL = 7 * 24 * time.Hour

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Jobs  libjobs.Enqueuer
	Tx    database.TxRunner
	Audit *audit.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// OfferOrganization offers the organization to one of its members.
func (o *Operations) OfferOrganization(ctx context.Context, organizationID, memberID uuid.UUID) (*models.Transfer, error) {
	ident, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}
	org, err := o.DB.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	if memberID == ident.Sub.ID {
		return nil, errs.ErrTransferToSelf
	}
	err = o.isMember(ctx, memberID, organizationID)
	if err != nil {
		return nil, err
	}
	event := audit.Event{Action: models.AuditOrganizationOffered, OrganizationID: &organizationID, Target: &organizationID, After: audit.Fields{"to": memberID}}
	return o.offer(ctx, event, models.Transfer{OrganizationID: &organizationID, Name: org.Name, ToActorID: &memberID, OfferedBy: ident.Sub.ID}, []uuid.UUID{memberID})
}

// OfferWallet offers a wallet to an organization the owner is in, or an
// organization's wallet to one of its members.
func (o *Operations) OfferWallet(ctx context.Context, walletID uuid.UUID, organizationID, memberID *uuid.UUID) (*models.Transfer, error) {
	ident, err := o.Authz.Wallet(ctx, walletID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}
	wallet, err := o.DB.GetWalletByID(ctx, walletID)
	if err != nil {
		return nil, err
	}
	var receivers []uuid.UUID
	var to uuid.UUID
	switch {
	case organizationID != nil && memberID == nil:
		if wallet.OrganizationID != nil && *wallet.OrganizationID == *organizationID {
			return nil, errs.ErrTransferToSelf
		}
		to = *organizationID
		receivers, err = o.admins(ctx, *organizationID)
	case memberID != nil && organizationID == nil && wallet.OrganizationID != nil:
		to, receivers = *memberID, []uuid.UUID{*memberID}
		err = o.isMember(ctx, *memberID, *wallet.OrganizationID)
	default:
		return nil, errs.ErrTransferTarget
	}
	if err != nil {
		return nil, err
	}
	event := audit.Event{Action: models.AuditWalletOffered, WalletID: &walletID, Target: &walletID, After: audit.Fields{"to": to}}
	return o.offer(ctx, event, models.Transfer{
		WalletID: &walletID, Name: wallet.Name, ToActorID: memberID, ToOrganizationID: organizationID, OfferedBy: ident.Sub.ID,
	}, receivers)
}

func (o *Operations) isMember(ctx context.Context, actorID, organizationID uuid.UUID) error {
	_, err := o.DB.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{MemberID: actorID, OrganizationID: organizationID})
	if errors.Is(err, database.ErrNotFound) {
		return errs.ErrNotOrgMember
	}
	return err
}

// admins are who can accept for an organization the caller is in.
func (o *Operations) admins(ctx context.Context, organizationID uuid.UUID) (admins []uuid.UUID, err error) {
	_, err = o.Authz.Org(ctx, organizationID, models.OrganizationRoleMember)
	if err != nil {
		return nil, err
	}
	members, err := o.DB.ListOrganizationMembers(ctx, organizationID)
	for _, member := range members {
		if member.Role.Rank() >= models.OrganizationRoleAdmin.Rank() {
			admins = append(admins, member.MemberID)
		}
	}
	return admins, err
}

func (o *Operations) offer(ctx context.Context, event audit.Event, offered models.Transfer, receivers []uuid.UUID) (*models.Transfer, error) {
	offered.ExpiresAt = time.Now().Add(offerTTL)
	var transfer *models.Transfer
	err := o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.ExpireTransfers(ctx) // so an old offer doesn't keep a new one out
		if err != nil {
			return err
		}
		created, err := o.DB.CreateTransfer(ctx, sqlc.CreateTransferParams{
			OrganizationID: offered.OrganizationID, WalletID: offered.WalletID, ToActorID: offered.ToActorID, ToOrganizationID: offered.ToOrganizationID,
			OfferedBy: offered.OfferedBy, ExpiresAt: offered.ExpiresAt,
		})
		if err != nil {
			return err
		}
		created.Name = offered.Name
		transfer = created
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}
	for _, receiver := range receivers {
		o.tell(ctx, receiver, models.NotificationTransferOffered, transfer)
	}
	return transfer, nil
}

func (o *Operations) tell(ctx context.Context, person uuid.UUID, about models.NotificationKind, transfer *models.Transfer) {
	notify.Enqueue(ctx, o.Jobs, notify.PersonArgs{
		ActorID: person, About: about, Reference: transfer.ID,
		Details: models.NotificationDetails{OrganizationID: transfer.OrganizationID, WalletID: transfer.WalletID, Name: transfer.Name},
	})
}

func (o *Operations) ListMyTransfers(ctx context.Context, caller *idx.Identity) ([]models.Transfer, error) {
	return o.DB.ListTransfers(ctx, &caller.Sub.ID)
}

func (o *Operations) AcceptTransfer(ctx context.Context, caller *idx.Identity, transferID uuid.UUID) error {
	transfer, err := o.DB.GetOpenTransfer(ctx, transferID)
	if err != nil {
		return err
	}
	if !o.receives(ctx, transfer, caller.Sub.ID) {
		return errs.ErrTransferNotFound
	}
	event := audit.Event{After: audit.Fields{"from": transfer.OfferedBy, "to": caller.Sub.ID}}
	if transfer.OrganizationID != nil {
		event.Action, event.OrganizationID, event.Target = models.AuditOrganizationTransferred, transfer.OrganizationID, transfer.OrganizationID
		// They may have left since.
		err = o.isMember(ctx, caller.Sub.ID, *transfer.OrganizationID)
	} else {
		event.Action, event.WalletID, event.Target = models.AuditWalletTransferred, transfer.WalletID, transfer.WalletID
		// The organization it leaves sees that it left. The one it goes to
		// sees all of the wallet's entries.
		event.OrganizationID, err = o.leaving(ctx, *transfer.WalletID)
	}
	if err != nil {
		return err
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.AnswerTransfer(ctx, sqlc.AnswerTransferParams{ID: transferID, Status: models.TransferAccepted})
		if err != nil {
			return err
		}
		if transfer.OrganizationID != nil {
			err = o.DB.HandOverOrganization(ctx, sqlc.HandOverOrganizationParams{ID: *transfer.OrganizationID, OldOwner: transfer.OfferedBy, NewOwner: caller.Sub.ID})
		} else {
			err = o.DB.HandOverWallet(ctx, sqlc.HandOverWalletParams{
				ID: *transfer.WalletID, OfferedBy: transfer.OfferedBy, ToActor: transfer.ToActorID, ToOrganization: transfer.ToOrganizationID,
			})
		}
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return err
	}
	o.tell(ctx, transfer.OfferedBy, models.NotificationTransferAccepted, transfer)
	if transfer.WalletID != nil {
		notify.Enqueue(ctx, o.Jobs, notify.WalletArgs{WalletID: *transfer.WalletID, About: models.NotificationReplaceKeys, Reference: transfer.ID})
	}
	return nil
}

func (o *Operations) leaving(ctx context.Context, walletID uuid.UUID) (*uuid.UUID, error) {
	wallet, err := o.DB.GetWalletByID(ctx, walletID)
	if err != nil {
		return nil, err
	}
	return wallet.OrganizationID, nil
}

// receives reports whether the caller can answer for who it was offered to.
func (o *Operations) receives(ctx context.Context, transfer *models.Transfer, caller uuid.UUID) bool {
	if transfer.ToActorID != nil {
		return *transfer.ToActorID == caller
	}
	_, err := o.Authz.Org(ctx, *transfer.ToOrganizationID, models.OrganizationRoleAdmin)
	return err == nil
}

// EndTransfer is the one who offered taking it back, or the other saying no.
func (o *Operations) EndTransfer(ctx context.Context, caller *idx.Identity, transferID uuid.UUID) error {
	transfer, err := o.DB.GetOpenTransfer(ctx, transferID)
	if err != nil {
		return err
	}
	switch {
	case caller.Sub.ID == transfer.OfferedBy:
		return o.DB.AnswerTransfer(ctx, sqlc.AnswerTransferParams{ID: transferID, Status: models.TransferCancelled})
	case o.receives(ctx, transfer, caller.Sub.ID):
		return o.DB.AnswerTransfer(ctx, sqlc.AnswerTransferParams{ID: transferID, Status: models.TransferDeclined})
	}
	return errs.ErrTransferNotFound
}
