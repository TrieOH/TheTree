// Package accounts closes people's accounts: Informd's side first, and then
// the account itself, in IdentityX.
package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

const daysKept = 30 // IdentityX's, and that of what was deleted

// OpenPastDeadline is what people who missed a legal deadline may still use:
// they can take their data and leave. Nobody leaves while they own an
// organization, so handing it over or deleting it stays open too.
var OpenPastDeadline = []string{
	"previewClosing", "closeAccount", "listMyForms", "exportResponses",
	"listOrganizations", "offerOrganization", "previewOrganizationDeletion", "deleteOrganization",
}

type Deps struct {
	DB    *db.DB
	IDX   *idx.Client
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("accounts.check", o.Check)}
}

func (o *Operations) PreviewClosing(ctx context.Context, caller *idx.Identity) (*models.Closing, error) {
	return o.preview(ctx, caller.Sub.ID)
}

func (o *Operations) preview(ctx context.Context, userID uuid.UUID) (*models.Closing, error) {
	closing := &models.Closing{Organizations: []string{}, Namespaces: []string{}, Forms: []string{}, ErasedAt: time.Now().AddDate(0, 0, daysKept)}
	organizations, err := o.DB.ListOwnedOrganizations(ctx, userID)
	if err != nil {
		return nil, err
	}
	for i := range organizations {
		closing.Organizations = append(closing.Organizations, organizations[i].Name)
	}
	own, err := o.DB.ListOwnNames(ctx, &userID)
	for _, thing := range own {
		if thing.Kind == "form" {
			closing.Forms = append(closing.Forms, thing.Name)
		} else {
			closing.Namespaces = append(closing.Namespaces, thing.Name)
		}
	}
	return closing, err
}

// CloseAccount turns what is the caller's own off, and then has IdentityX
// close the account. If IdentityX doesn't, it's turned on again.
func (o *Operations) CloseAccount(ctx context.Context, caller *idx.Identity) error {
	me := caller.Sub.ID
	closing, err := o.preview(ctx, me)
	if err != nil {
		return err
	}
	if len(closing.Organizations) > 0 {
		return &errs.AccountInUseError{Organizations: strings.Join(closing.Organizations, ", ")}
	}
	err = o.close(ctx, me, time.Now())
	if err != nil {
		return err
	}
	// The browser may leave now, but both sides have to end up the same.
	ctx = context.WithoutCancel(ctx)
	failed := o.deactivate(ctx, authz.Session(ctx))
	if failed == nil {
		return nil
	}
	if errors.Is(failed, errs.ErrIdentityXUnavailable) {
		actor, err := o.IDX.Actors.GetByID(ctx, me)
		if err != nil {
			return failed // nobody knows; Check finds out
		}
		if actor.DeactivatedAt != nil {
			return nil // only its answer was lost
		}
	}
	return errors.Join(failed, o.reopen(ctx, me))
}

// deactivate has IdentityX close the account the session belongs to.
func (o *Operations) deactivate(ctx context.Context, session string) error {
	err := o.IDX.Actors.Deactivate(ctx, session)
	if err == nil {
		return nil
	}
	refusal, ok := errors.AsType[*idx.APIError](err)
	if !ok || refusal.StatusCode >= http.StatusInternalServerError {
		return errs.ErrIdentityXUnavailable
	}
	return &errs.AccountNotClosedError{Reason: refusal.Message}
}

func (o *Operations) close(ctx context.Context, userID uuid.UUID, at time.Time) error {
	at = at.UTC().Truncate(time.Microsecond) // as exact as the database keeps it
	event := audit_log.Event{Action: models.AuditAccountClosed, Target: &userID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		err := o.DB.AddClosedAccount(ctx, db.AddClosedAccountParams{UserID: userID, ClosedAt: at})
		if err != nil {
			return err
		}
		return o.setDeleted(ctx, userID, nil, &at)
	})
}

// reopen brings back only what went with the account.
func (o *Operations) reopen(ctx context.Context, userID uuid.UUID) error {
	event := audit_log.Event{Action: models.AuditAccountReopened, Target: &userID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		closedAt, err := o.DB.GetClosedAccount(ctx, userID)
		if err != nil || closedAt == nil {
			return err
		}
		err = o.setDeleted(ctx, userID, closedAt, nil)
		if err != nil {
			return err
		}
		return o.DB.DeleteClosedAccount(ctx, userID)
	})
}

func (o *Operations) setDeleted(ctx context.Context, userID uuid.UUID, was, becomes *time.Time) error {
	return errors.Join(
		o.DB.SetOwnFormsDeleted(ctx, db.SetOwnFormsDeletedParams{UserID: &userID, Was: was, Becomes: becomes}),
		o.DB.SetOwnGroupsDeleted(ctx, db.SetOwnGroupsDeletedParams{UserID: &userID, Was: was, Becomes: becomes}),
		o.DB.SetOwnNamespacesDeleted(ctx, db.SetOwnNamespacesDeletedParams{UserID: &userID, Was: was, Becomes: becomes}),
	)
}

// Returned gives someone their things back when they signed in to a closed
// account, which reopens it in IdentityX.
func (o *Operations) Returned(ctx context.Context, userID uuid.UUID) error {
	closedAt, err := o.DB.GetClosedAccount(ctx, userID)
	if err != nil || closedAt == nil {
		return err
	}
	actor, err := o.IDX.Actors.GetByID(ctx, userID)
	if err != nil {
		return errs.ErrIdentityXUnavailable
	}
	return o.check(ctx, userID, actor.DeactivatedAt)
}

// Check asks IdentityX about closed accounts, and about owners, who can close
// theirs there without Informd knowing.
func (o *Operations) Check(ctx context.Context) error {
	return errors.Join(o.checkAll(ctx), o.DB.ForgetClosedAccounts(ctx))
}

func (o *Operations) checkAll(ctx context.Context) error {
	people, err := o.DB.ListAccountsToCheck(ctx)
	if err != nil || len(people) == 0 {
		return err
	}
	actors, err := o.IDX.Actors.BatchGet(ctx, people)
	if err != nil {
		return fmt.Errorf("%w: %w", errs.ErrIdentityXUnavailable, err)
	}
	for _, actor := range actors {
		err = errors.Join(err, o.check(ctx, actor.ID, actor.DeactivatedAt))
	}
	if unknown := len(people) - len(actors); unknown > 0 {
		err = errors.Join(err, fmt.Errorf("IdentityX doesn't know %d of the %d accounts", unknown, len(people)))
	}
	return err
}

// check makes Informd's side the same as IdentityX's, where the account was
// closed at that time, or is in use if nil. It only turns things off when
// IdentityX says the account was closed, and never because it doesn't know it.
func (o *Operations) check(ctx context.Context, userID uuid.UUID, at *time.Time) error {
	closedAt, err := o.DB.GetClosedAccount(ctx, userID)
	if err != nil {
		return err
	}
	switch {
	case at == nil && closedAt != nil:
		err = o.reopen(ctx, userID)
	case at != nil && closedAt == nil:
		err = o.gone(ctx, userID, *at)
	}
	return errors.Join(err, o.DB.MarkAccountChecked(ctx, userID))
}

// gone turns off what belongs to someone who closed their account in
// IdentityX. An organization's other members still use it, so a person of ours
// has to look at it.
func (o *Operations) gone(ctx context.Context, userID uuid.UUID, at time.Time) error {
	organizations, err := o.DB.ListOwnedOrganizations(ctx, userID)
	if err != nil {
		return err
	}
	for i := range organizations {
		telemetry.Alert(ctx, "informd", "owner_gone", slog.String("organization_id", organizations[i].ID.String()))
	}
	return o.close(ctx, userID, at)
}
