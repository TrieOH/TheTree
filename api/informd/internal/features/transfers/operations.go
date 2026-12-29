// Package transfers hands an organization, a namespace, a group or a form over
// to someone else. Whoever gets it has to accept.
package transfers

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/gen/jobs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/notifications"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/types"
)

const (
	daysOpen = 7
	// perDay keeps one person from using up everyone's email.
	perDay = 20
)

type Deps struct {
	DB       *db.DB
	Authz    *authz.Service
	Audit    *audit_log.Log
	Accounts identityx.Accounts
	Queue    *jobs.Queue
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) OfferOrganization(ctx context.Context, organizationID uuid.UUID, body models.OfferOrganizationInput) (*models.Transfer, error) {
	return o.offer(ctx, models.AtOrganization(organizationID), &body.Email, models.Place{})
}

func (o *Operations) OfferNamespace(ctx context.Context, namespaceID uuid.UUID, body models.OfferNamespaceInput) (*models.Transfer, error) {
	return o.offer(ctx, models.AtNamespace(namespaceID), body.Email, models.Place{OrganizationID: body.OrganizationID})
}

func (o *Operations) OfferGroup(ctx context.Context, groupID uuid.UUID, body models.OfferGroupInput) (*models.Transfer, error) {
	return o.offer(ctx, models.AtGroup(groupID), nil, models.AtNamespace(body.NamespaceID))
}

func (o *Operations) OfferForm(ctx context.Context, formID uuid.UUID, body models.OfferFormInput) (*models.Transfer, error) {
	if body.Email != nil {
		_, err := o.Authz.Form(ctx, formID, models.RoleOwner)
		if err != nil {
			return nil, err
		}
		form, err := o.DB.GetFormByID(ctx, formID)
		if err != nil {
			return nil, err
		}
		if form.OwnerID == nil {
			return nil, errs.ErrFormOfNamespace
		}
	}
	return o.offer(ctx, models.AtForm(formID), body.Email, models.Place{NamespaceID: body.NamespaceID, GroupID: body.GroupID})
}

// offer is for the owner of something, or of what it's in. A receiver that
// doesn't exist is refused, and an address answers the same with an account or
// without one.
func (o *Operations) offer(ctx context.Context, what models.Place, email *types.Email, to models.Place) (*models.Transfer, error) {
	caller, err := o.Authz.At(ctx, what, models.RoleOwner)
	if err != nil {
		return nil, err
	}
	err = o.exists(ctx, to)
	if err != nil {
		return nil, err
	}
	params := db.CreateTransferParams{
		OrganizationID: what.OrganizationID, NamespaceID: what.NamespaceID, GroupID: what.GroupID, FormID: what.FormID,
		ToOrganizationID: to.OrganizationID, ToNamespaceID: to.NamespaceID, ToGroupID: to.GroupID, OfferedBy: caller.ID, ExpiresAt: time.Now().AddDate(0, 0, daysOpen),
	}
	if email != nil {
		params.ToEmail = new(string(email.Normalize()))
	}
	event := new(audit_log.At(what, audit_log.Event{Action: models.AuditTransferOffered, After: audit_log.Fields{
		"to_organization_id": to.OrganizationID, "to_namespace_id": to.NamespaceID, "to_group_id": to.GroupID,
	}}))
	var transfer *models.Transfer
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		today, err := o.DB.CountTransfersToday(ctx, caller.ID)
		if err != nil {
			return err
		}
		if today >= perDay {
			return errs.ErrTooManyTransfers
		}
		err = o.DB.ExpireTransfers(ctx)
		if err != nil {
			return err
		}
		id, err := o.DB.CreateTransfer(ctx, params)
		if err != nil {
			return err
		}
		event.Target = &id
		transfer, err = o.DB.GetOpenTransfer(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	notice := models.Notice{Kind: models.NotificationTransferOffered, ReferenceID: transfer.ID, Details: models.NotificationDetails{Name: transfer.Name}}
	if transfer.ToEmail != nil {
		notifications.Queued(ctx, o.Queue.NotificationAddress(ctx, models.AddressNotice{Notice: notice, Email: *transfer.ToEmail}))
	} else {
		notifications.Queued(ctx, o.Queue.NotificationPlace(ctx, models.PlaceNotice{Notice: notice, Place: to}))
	}
	return transfer, nil
}

// exists refuses a place that isn't there. Knowing its ID is enough to offer
// it something: its admins have to accept.
func (o *Operations) exists(ctx context.Context, to models.Place) (err error) {
	if to.OrganizationID != nil {
		_, err = o.DB.GetOrganizationByID(ctx, *to.OrganizationID)
	}
	if err == nil && to.NamespaceID != nil {
		_, err = o.DB.GetNamespaceByID(ctx, *to.NamespaceID)
	}
	if err == nil && to.GroupID != nil {
		_, err = o.DB.GetGroupByID(ctx, *to.GroupID)
	}
	return err
}

// address is the caller's own, empty when nobody checked it.
func (o *Operations) address(ctx context.Context, caller *idx.Identity) (string, error) {
	actor, err := o.Accounts.GetByID(ctx, caller.Sub.ID)
	if errors.Is(err, identityx.ErrNoAccount) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return identityx.VerifiedEmail(actor), nil
}

func (o *Operations) ListMyTransfers(ctx context.Context, caller *idx.Identity) ([]models.Transfer, error) {
	address, err := o.address(ctx, caller)
	if err != nil {
		return nil, err
	}
	params := db.ListOpenTransfersParams{UserID: caller.Sub.ID}
	if address != "" {
		params.Email = &address
	}
	return o.DB.ListOpenTransfers(ctx, params)
}

// receives says if the caller can answer for who it was offered to.
func (o *Operations) receives(ctx context.Context, caller *idx.Identity, transfer *models.Transfer) (bool, error) {
	if transfer.ToEmail != nil {
		address, err := o.address(ctx, caller)
		return address != "" && strings.EqualFold(address, *transfer.ToEmail), err
	}
	role, err := o.Authz.RoleOf(ctx, transfer.To(), caller.Sub.ID)
	return libauthz.AtLeast(role, models.RoleAdmin) == nil, err
}

// EndTransfer is whoever offered taking it back, or the other saying no.
func (o *Operations) EndTransfer(ctx context.Context, caller *idx.Identity, transferID uuid.UUID) error {
	transfer, err := o.DB.GetOpenTransfer(ctx, transferID)
	if err != nil {
		return err
	}
	status := models.TransferCancelled
	if caller.Sub.ID != transfer.OfferedBy {
		mine, err := o.receives(ctx, caller, transfer)
		if err != nil {
			return err
		}
		if !mine {
			return errs.ErrTransferNotFound
		}
		status = models.TransferDeclined
	}
	return o.DB.AnswerTransfer(ctx, db.AnswerTransferParams{ID: transferID, Status: status})
}
