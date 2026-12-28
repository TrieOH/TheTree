// Package accounts closes people's accounts: Payssage's side first, and then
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

	"payssage/gen/db"
	"payssage/gen/errs"
	"payssage/internal/features/audit_log"
	"payssage/internal/rules/authz"
	"payssage/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/jobs"
)

const keepFor = 30 * 24 * time.Hour // IdentityX's, and that of deleted wallets

// OpenPastDeadline is what people who missed a legal deadline may still use.
// They can take their data and leave, and nobody leaves while they own an
// organization, so handing it over or deleting it stays open too.
var OpenPastDeadline = []string{
	"previewClosing", "closeAccount", "exportPayments", "exportSellers",
	"listOrganizations", "offerOrganization", "previewOrganizationDeletion", "deleteOrganization",
}

type Deps struct {
	DB    *db.DB
	IDX   *idx.Client
	Audit *audit_log.Log
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) PreviewClosing(ctx context.Context, caller *idx.Identity) (*models.Closing, error) {
	return o.preview(ctx, caller.Sub.ID)
}

func (o *Operations) preview(ctx context.Context, actorID uuid.UUID) (*models.Closing, error) {
	closing := &models.Closing{Organizations: []string{}, WalletsInProgress: []string{}, Wallets: []string{}, ErasedAt: time.Now().Add(keepFor)}
	orgs, err := o.DB.ListOwnedOrganizations(ctx, db.ListOwnedOrganizationsParams{OwnerID: actorID})
	if err != nil {
		return nil, err
	}
	for _, org := range orgs {
		closing.Organizations = append(closing.Organizations, org.Name)
	}
	wallets, err := o.DB.ListOwnWallets(ctx, actorID)
	for _, wallet := range wallets {
		closing.Wallets = append(closing.Wallets, wallet.Name)
		if wallet.InProgress {
			closing.WalletsInProgress = append(closing.WalletsInProgress, wallet.Name)
		}
	}
	return closing, err
}

// CloseAccount turns the caller's own wallets off, and then has IdentityX
// close the account. If IdentityX doesn't, they are turned on again.
func (o *Operations) CloseAccount(ctx context.Context, caller *idx.Identity) error {
	me := caller.Sub.ID
	event := audit_log.Event{Action: models.AuditAccountClosed, Target: &me}
	err := o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		err := o.DB.LockOwnWallets(ctx, me)
		if err != nil {
			return err
		}
		closing, err := o.preview(ctx, me)
		if err != nil {
			return err
		}
		var reasons []string
		for _, name := range closing.Organizations {
			reasons = append(reasons, "you own the organization "+name)
		}
		for _, name := range closing.WalletsInProgress {
			reasons = append(reasons, "the wallet "+name+" has payments or refunds in progress")
		}
		if len(reasons) > 0 {
			return &errs.AccountInUseError{Reasons: strings.Join(reasons, "; ")}
		}
		return o.DB.CloseAccount(ctx, db.CloseAccountParams{ActorID: me, ClosedAt: time.Now()})
	})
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

func (o *Operations) reopen(ctx context.Context, actorID uuid.UUID) error {
	event := audit_log.Event{Action: models.AuditAccountReopened, Target: &actorID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.ReopenAccount(ctx, actorID)
	})
}

// Returned gives someone their wallets back when they signed in to a closed
// account, which reopens it in IdentityX.
func (o *Operations) Returned(ctx context.Context, actorID uuid.UUID) error {
	closed, err := o.DB.IsAccountClosed(ctx, actorID)
	if err != nil || !closed {
		return err
	}
	actor, err := o.IDX.Actors.GetByID(ctx, actorID)
	if err != nil {
		return errs.ErrIdentityXUnavailable
	}
	return o.check(ctx, actorID, actor.DeactivatedAt)
}

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Every(checkEvery, "accounts.check", o.Check)}
}

// checkEvery bounds how long the wallets of somebody who closed their account
// in IdentityX keep going.
const checkEvery = 6 * time.Hour

// Check asks IdentityX about closed accounts, and about owners, who can close
// theirs there without Payssage knowing.
func (o *Operations) Check(ctx context.Context) error {
	return errors.Join(o.checkAll(ctx), o.DB.ForgetClosedAccounts(ctx))
}

func (o *Operations) checkAll(ctx context.Context) error {
	people, err := o.DB.ListAccountsToCheck(ctx)
	if err != nil {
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

// check makes Payssage's side the same as IdentityX's, where the account was
// closed at that time, or is in use if nil. It only stops wallets when
// IdentityX says the account was closed, and never because it doesn't know it.
func (o *Operations) check(ctx context.Context, actorID uuid.UUID, at *time.Time) error {
	closed, err := o.DB.IsAccountClosed(ctx, actorID)
	if err != nil {
		return err
	}
	switch {
	case at == nil && closed:
		err = o.reopen(ctx, actorID)
	case at != nil && !closed:
		err = o.gone(ctx, actorID, *at)
	}
	return errors.Join(err, o.DB.MarkAccountChecked(ctx, actorID))
}

// gone stops the wallets of someone who closed their account in IdentityX.
func (o *Operations) gone(ctx context.Context, actorID uuid.UUID, at time.Time) error {
	orgs, err := o.DB.ListOwnedOrganizations(ctx, db.ListOwnedOrganizationsParams{OwnerID: actorID})
	if err != nil {
		return err
	}
	for _, org := range orgs {
		// Its other members still use it, so a person has to look at it.
		models.AlertOwnerGone.Raise(ctx, slog.String("organization_id", org.ID.String()))
	}
	event := audit_log.Event{Action: models.AuditAccountClosed, Target: &actorID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		return o.DB.CloseAccount(ctx, db.CloseAccountParams{ActorID: actorID, ClosedAt: at})
	})
}
