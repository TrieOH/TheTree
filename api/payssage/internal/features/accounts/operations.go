// Package accounts closes people's accounts: Payssage's side first, and then
// the account itself, in IdentityX.
package accounts

import (
	"context"
	"errors"
	"log/slog"
	"payssage/errs"
	"payssage/internal/alerts"
	"payssage/internal/audit"
	"payssage/internal/authz"
	"payssage/models"
	"payssage/ports"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

const keepFor = 30 * 24 * time.Hour // IdentityX's, and that of deleted wallets

type Deps struct {
	Accounts  ports.AccountRepo
	IdentityX ports.AccountProvider
	Orgs      ports.OrganizationRepo
	Authz     *authz.Service
	Tx        database.TxRunner
	Audit     *audit.Log
	// UniventsWalletID is never stopped by itself.
	UniventsWalletID uuid.UUID
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) PreviewClosing(ctx context.Context) (*models.Closing, error) {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return nil, err
	}
	return o.preview(ctx, ident.Sub.ID)
}

func (o *Operations) preview(ctx context.Context, actorID uuid.UUID) (*models.Closing, error) {
	closing := &models.Closing{Organizations: []string{}, WalletsInProgress: []string{}, Wallets: []string{}, ErasedAt: time.Now().Add(keepFor)}
	orgs, err := o.Orgs.ListOwned(ctx, actorID, false)
	if err != nil {
		return nil, err
	}
	for _, org := range orgs {
		closing.Organizations = append(closing.Organizations, org.Name)
	}
	wallets, inProgress, err := o.Accounts.Wallets(ctx, actorID)
	closing.Wallets, closing.WalletsInProgress = append(closing.Wallets, wallets...), append(closing.WalletsInProgress, inProgress...)
	return closing, err
}

// CloseAccount turns the caller's own wallets off, and then has IdentityX
// close the account. If IdentityX doesn't, they are turned on again.
func (o *Operations) CloseAccount(ctx context.Context) error {
	ident, err := o.Authz.Person(ctx)
	if err != nil {
		return err
	}
	me := ident.Sub.ID
	event := audit.Event{Action: models.AuditAccountClosed, Target: &me}
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Accounts.LockWallets(ctx, me)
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
		err = o.Accounts.Close(ctx, me, time.Now(), uuid.UUID{})
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, event)
	})
	if err != nil {
		o.Audit.FailedIf(ctx, err, event)
		return err
	}
	// The browser may leave now, but both sides have to end up the same.
	ctx = context.WithoutCancel(ctx)
	failed := o.IdentityX.Deactivate(ctx, authz.Session(ctx))
	if failed == nil {
		return nil
	}
	if errors.Is(failed, errs.ErrIdentityXUnavailable) {
		at, err := o.IdentityX.DeactivatedAt(ctx, me)
		if err != nil {
			return failed // nobody knows; Check finds out
		}
		if at != nil {
			return nil // only its answer was lost
		}
	}
	return errors.Join(failed, o.reopen(ctx, me))
}

func (o *Operations) reopen(ctx context.Context, actorID uuid.UUID) error {
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Accounts.Reopen(ctx, actorID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{Action: models.AuditAccountReopened, Target: &actorID})
	})
}

// Returned gives someone their wallets back when they signed in to a closed
// account, which reopens it in IdentityX.
func (o *Operations) Returned(ctx context.Context, actorID uuid.UUID) error {
	closed, err := o.Accounts.IsClosed(ctx, actorID)
	if err != nil || !closed {
		return err
	}
	return o.check(ctx, actorID)
}

// CheckArgs asks IdentityX about closed accounts, and about owners, who can
// close theirs there without Payssage knowing.
type CheckArgs struct{}

func (CheckArgs) Kind() string { return "accounts.check" }

func (o *Operations) Check(ctx context.Context, _ CheckArgs) error {
	people, err := o.Accounts.ListToCheck(ctx, o.UniventsWalletID)
	for _, person := range people {
		err = errors.Join(err, o.check(ctx, person))
	}
	return errors.Join(err, o.Accounts.Forget(ctx))
}

// check makes Payssage's side the same as IdentityX's. It only stops wallets
// when IdentityX says the account was closed, and never because it doesn't
// know it.
func (o *Operations) check(ctx context.Context, actorID uuid.UUID) error {
	at, err := o.IdentityX.DeactivatedAt(ctx, actorID)
	if err != nil {
		return err
	}
	closed, err := o.Accounts.IsClosed(ctx, actorID)
	if err != nil {
		return err
	}
	switch {
	case at == nil && closed:
		err = o.reopen(ctx, actorID)
	case at != nil && !closed:
		err = o.gone(ctx, actorID, *at)
	}
	return errors.Join(err, o.Accounts.MarkChecked(ctx, actorID))
}

// gone stops the wallets of someone who closed their account in IdentityX.
func (o *Operations) gone(ctx context.Context, actorID uuid.UUID, at time.Time) error {
	orgs, err := o.Orgs.ListOwned(ctx, actorID, false)
	if err != nil {
		return err
	}
	for _, org := range orgs {
		// Its other members still use it, so a person has to look at it.
		alerts.Raise(ctx, alerts.OwnerGone, slog.String("organization_id", org.ID.String()))
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.Accounts.Close(ctx, actorID, at, o.UniventsWalletID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{Action: models.AuditAccountClosed, Target: &actorID})
	})
}
