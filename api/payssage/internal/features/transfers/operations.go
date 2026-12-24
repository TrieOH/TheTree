package transfers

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

const offerTTL = 7 * 24 * time.Hour

type Deps struct {
	Transfers ports.TransferRepo
	Orgs      ports.OrganizationRepo
	Authz     *authz.Service
	Jobs      libjobs.Enqueuer
	Tx        database.TxRunner
	Audit     *audit.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// OfferOrganization offers the organization to one of its members.
func (o *Operations) OfferOrganization(ctx context.Context, organizationID, memberID uuid.UUID) (*models.Transfer, error) {
	ident, err := o.Authz.Org(ctx, organizationID, models.OrganizationRoleOwner)
	if err != nil {
		return nil, err
	}
	org, err := o.Orgs.GetByID(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	if memberID == org.OwnerID {
		return nil, errs.ErrTransferToSelf
	}
	_, err = o.Orgs.GetMember(ctx, memberID, organizationID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, errs.ErrNotOrgMember
	}
	if err != nil {
		return nil, err
	}
	event := audit.Event{
		Action: models.AuditOrganizationOffered, OrganizationID: &organizationID, Target: &organizationID, After: audit.Fields{"to": memberID},
	}
	var transfer *models.Transfer
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		transfer, err = o.Transfers.Create(ctx, models.Transfer{
			OrganizationID: organizationID, Name: org.Name, ToActorID: memberID, OfferedBy: ident.Sub.ID, ExpiresAt: time.Now().Add(offerTTL),
		})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	if err != nil {
		return nil, err
	}
	notify.Enqueue(ctx, o.Jobs, notify.PersonArgs{
		ActorID: memberID, About: models.NotificationTransferOffered, Reference: transfer.ID,
		Details: models.NotificationDetails{OrganizationID: &organizationID, Name: org.Name},
	})
	return transfer, nil
}

func (o *Operations) ListMyTransfers(ctx context.Context) ([]models.Transfer, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}
	return o.Transfers.ListOpen(ctx, ident.Sub.ID)
}

func (o *Operations) AcceptTransfer(ctx context.Context, transferID uuid.UUID) error {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return err
	}
	transfer, err := o.Transfers.GetOpen(ctx, transferID)
	if err != nil {
		return err
	}
	if transfer.ToActorID != ident.Sub.ID {
		return errs.ErrTransferNotFound
	}
	event := audit.Event{
		Action: models.AuditOrganizationTransferred, OrganizationID: &transfer.OrganizationID, Target: &transfer.OrganizationID,
		After: audit.Fields{"from": transfer.OfferedBy, "to": ident.Sub.ID},
	}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Transfers.Answer(ctx, transferID, models.TransferAccepted)
		if err != nil {
			return err
		}
		// They may have left since.
		_, err = o.Orgs.GetMember(ctx, ident.Sub.ID, transfer.OrganizationID)
		if err != nil {
			return err
		}
		err = o.Orgs.HandOver(ctx, transfer.OrganizationID, transfer.OfferedBy, ident.Sub.ID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	o.Audit.FailedIf(ctx, err, event)
	return err
}

// EndTransfer is the one who offered taking it back, or the other saying no.
func (o *Operations) EndTransfer(ctx context.Context, transferID uuid.UUID) error {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return err
	}
	transfer, err := o.Transfers.GetOpen(ctx, transferID)
	if err != nil {
		return err
	}
	switch ident.Sub.ID {
	case transfer.OfferedBy:
		return o.Transfers.Answer(ctx, transferID, models.TransferCancelled)
	case transfer.ToActorID:
		return o.Transfers.Answer(ctx, transferID, models.TransferDeclined)
	}
	return errs.ErrTransferNotFound
}
