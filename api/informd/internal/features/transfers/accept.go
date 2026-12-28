package transfers

import (
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/forms"
	"Informd/internal/features/notifications"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// AcceptTransfer hands it over. Whoever offered it must still own it.
func (o *Operations) AcceptTransfer(ctx context.Context, caller *idx.Identity, transferID uuid.UUID) error {
	transfer, err := o.DB.GetOpenTransfer(ctx, transferID)
	if err != nil {
		return err
	}
	mine, err := o.receives(ctx, caller, transfer)
	if err != nil {
		return err
	}
	role, err := o.Authz.RoleOf(ctx, transfer.Place(), transfer.OfferedBy)
	if err != nil {
		return err
	}
	if !mine || role != models.RoleOwner {
		return errs.ErrTransferNotFound
	}
	what, to := transfer.Place(), transfer.To()
	event := new(audit_log.At(what, audit_log.Event{Action: models.AuditTransferAccepted, Target: &transferID, After: audit_log.Fields{
		"offered_by": transfer.OfferedBy, "to_organization_id": to.OrganizationID, "to_namespace_id": to.NamespaceID, "to_group_id": to.GroupID,
	}}))
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		err := o.DB.AnswerTransfer(ctx, db.AnswerTransferParams{ID: transferID, Status: models.TransferAccepted})
		if err != nil {
			return err
		}
		return o.handOver(ctx, transfer, caller.Sub.ID)
	})
	if err != nil {
		return err
	}
	notifications.Queued(ctx, o.Queue.NotificationPerson(ctx, models.PersonNotice{UserID: transfer.OfferedBy,
		Kind: models.NotificationTransferAccepted, ReferenceID: transferID, Details: models.NotificationDetails{Name: transfer.Name}}))
	return o.warn(ctx, transfer, caller.Sub.ID)
}

// warn tells whoever has it now that its app keys and webhooks came along:
// the old owner may still have them.
func (o *Operations) warn(ctx context.Context, transfer *models.Transfer, userID uuid.UUID) error {
	what := transfer.Place()
	access, err := o.DB.HasAppAccess(ctx, db.HasAppAccessParams{OrganizationID: what.OrganizationID, NamespaceID: what.NamespaceID, GroupID: what.GroupID})
	if err != nil || access == nil || !*access {
		return err
	}
	notifications.Queued(ctx, o.Queue.NotificationPerson(ctx, models.PersonNotice{UserID: userID,
		Kind: models.NotificationReplaceKeys, ReferenceID: transfer.ID, Details: models.NotificationDetails{Name: transfer.Name}}))
	return nil
}

func (o *Operations) handOver(ctx context.Context, transfer *models.Transfer, userID uuid.UUID) error {
	what, to := transfer.Place(), transfer.To()
	switch {
	case what.OrganizationID != nil:
		err := o.DB.SetOrganizationOwner(ctx, db.SetOrganizationOwnerParams{ID: *what.OrganizationID, OwnerID: userID})
		if err != nil {
			return err
		}
		return o.newOwner(ctx, what, &userID)
	case what.NamespaceID != nil:
		owner := &userID
		if to.OrganizationID != nil {
			owner = nil
		}
		err := o.DB.SetNamespaceOwner(ctx, db.SetNamespaceOwnerParams{ID: *what.NamespaceID, OwnerID: owner, OrganizationID: to.OrganizationID})
		if err != nil {
			return err
		}
		return o.newOwner(ctx, what, owner)
	case what.GroupID != nil:
		_, err := o.DB.UpdateGroupNamespace(ctx, db.UpdateGroupNamespaceParams{ID: *what.GroupID, NamespaceID: *to.NamespaceID})
		return err
	case transfer.ToEmail != nil:
		err := o.DB.SetFormOwner(ctx, db.SetFormOwnerParams{ID: *what.FormID, OwnerID: &userID})
		if err != nil {
			return err
		}
		return o.newOwner(ctx, what, &userID)
	default:
		form, err := o.DB.LockForm(ctx, *what.FormID)
		if err != nil {
			return err
		}
		_, err = forms.Rehome(ctx, o.DB, form, to)
		return err
	}
}

// newOwner changes who owns a place, or leaves it without an owner of its own
// when what it's in now has one. The old one stays as an admin.
func (o *Operations) newOwner(ctx context.Context, at models.Place, userID *uuid.UUID) error {
	err := o.DB.OwnerToAdmin(ctx, db.OwnerToAdminParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, FormID: at.FormID})
	if err != nil || userID == nil {
		return err
	}
	return o.DB.PutOwner(ctx, db.PutOwnerParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, FormID: at.FormID, UserID: *userID})
}
