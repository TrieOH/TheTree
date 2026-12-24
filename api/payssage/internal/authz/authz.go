package authz

import (
	"context"
	"uuid"

	"payssage/errs"
	"payssage/models"
	"payssage/ports"

	libauthz "github.com/TrieOH/ts/kit/authz"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Service struct {
	orgs    ports.OrganizationRepo
	wallets ports.WalletRepo
}

func New(orgs ports.OrganizationRepo, wallets ports.WalletRepo) *Service {
	return &Service{orgs: orgs, wallets: wallets}
}

type (
	keyCtx         struct{}
	univentsKeyCtx struct{}
	claimedUserCtx struct{}
	sessionCtx     struct{}
)

// WithSession keeps the caller's own token, for what they ask of IdentityX
// through Payssage.
func WithSession(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, sessionCtx{}, token)
}

func Session(ctx context.Context) string {
	token, _ := ctx.Value(sessionCtx{}).(string)
	return token
}

// WithClaimedUser keeps the user an app says it acts for.
func WithClaimedUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, claimedUserCtx{}, user)
}

// Actor is who is acting. None of them means Payssage itself.
type Actor struct {
	Key         *models.WalletKey
	Person      *uuid.UUID
	Univents    bool // Person is Univents' IdentityX key
	ClaimedUser string
}

func Who(ctx context.Context) Actor {
	who := Actor{Key: Key(ctx), Univents: ctx.Value(univentsKeyCtx{}) != nil}
	who.ClaimedUser, _ = ctx.Value(claimedUserCtx{}).(string)
	ident, err := idx.RequireIdentity(ctx)
	if err == nil {
		who.Person = &ident.Sub.ID
	}
	return who
}

// WithUniventsKey says the caller is Univents' IdentityX key, and not a person,
// until its rework.
func WithUniventsKey(ctx context.Context) context.Context {
	return context.WithValue(ctx, univentsKeyCtx{}, true)
}

// WithKey makes a wallet key the caller. It has no identity on purpose: every
// check that asks for a person refuses it.
func WithKey(ctx context.Context, key *models.WalletKey) context.Context {
	return context.WithValue(ctx, keyCtx{}, key)
}

// Key is the wallet key calling, or nil when a person is.
func Key(ctx context.Context) *models.WalletKey {
	key, _ := ctx.Value(keyCtx{}).(*models.WalletKey)
	return key
}

// Caller names who is acting, for records: a person (actor), a wallet_key, or
// payssage itself.
func Caller(ctx context.Context) (kind, id string) {
	if key := Key(ctx); key != nil {
		return "wallet_key", key.ID.String()
	}
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return "payssage", ""
	}
	return "actor", ident.Sub.ID.String()
}

// Payments checks a caller who uses a wallet's payments and sellers: a person
// with at least minRole, or the wallet's own key.
func (s *Service) Payments(ctx context.Context, walletID uuid.UUID, minRole libauthz.Role) error {
	if key := Key(ctx); key != nil {
		if key.WalletID != walletID {
			return errs.ErrWalletKeyNotAllowed
		}
		return nil
	}
	_, err := s.Wallet(ctx, walletID, minRole)
	return err
}

// Refunds checks a caller who gives money back. An app needs two yeses: the
// key's and the wallet's.
func (s *Service) Refunds(ctx context.Context, walletID uuid.UUID) error {
	err := s.Payments(ctx, walletID, models.OrganizationRoleFinance)
	if err != nil {
		return err
	}
	key := Key(ctx)
	if key != nil && !key.CanRefund {
		return errs.ErrWalletKeyCantRefund
	}
	if key == nil && ctx.Value(univentsKeyCtx{}) == nil {
		return nil // a person
	}
	wallet, err := s.wallets.GetByID(ctx, walletID)
	if err != nil {
		return err
	}
	if !wallet.RefundsAllowed {
		return errs.ErrWalletRefundsOff
	}
	return nil
}

// Org resolves the caller from the identity the auth middleware wrote and
// checks they hold at least minRole on the organization. It returns the
// caller, so operations don't look it up again. A deleted organization is
// refused.
func (s *Service) Org(ctx context.Context, orgID uuid.UUID, minRole libauthz.Role) (*idx.Identity, error) {
	ident, deleted, err := s.AnyOrg(ctx, orgID, minRole)
	if err == nil && deleted {
		return nil, errs.ErrOrganizationDeleted
	}
	return ident, err
}

// AnyOrg is Org for what still works on a deleted one, like restoring it.
func (s *Service) AnyOrg(ctx context.Context, orgID uuid.UUID, minRole libauthz.Role) (_ *idx.Identity, deleted bool, _ error) {
	ident, err := s.Person(ctx)
	if err != nil {
		return nil, false, err
	}
	// An organization doesn't exist for who isn't in it, so this comes before
	// anything else is looked up.
	access, err := s.orgs.GetAccess(ctx, ident.Sub.ID, orgID)
	if err != nil {
		return nil, false, err
	}
	return ident, access.Deleted, libauthz.AtLeast(access.Role, minRole)
}

// Wallet resolves the caller like Org and checks they hold at least
// minRole on the wallet, directly or through its organization.
func (s *Service) Wallet(ctx context.Context, walletID uuid.UUID, minRole libauthz.Role) (*idx.Identity, error) {
	ident, deleted, err := s.AnyWallet(ctx, walletID, minRole)
	if err == nil && deleted {
		return nil, errs.ErrWalletDeleted
	}
	return ident, err
}

// AnyWallet is Wallet for what still works on a deleted one.
func (s *Service) AnyWallet(ctx context.Context, walletID uuid.UUID, minRole libauthz.Role) (_ *idx.Identity, deleted bool, _ error) {
	ident, err := s.Person(ctx)
	if err != nil {
		return nil, false, err
	}
	access, err := s.wallets.GetAccess(ctx, ident.Sub.ID, walletID)
	if err != nil {
		return nil, false, err
	}
	if access.Role == "" {
		return nil, false, libauthz.ErrInsufficientRole
	}
	return ident, access.Deleted, libauthz.AtLeast(access.Role, minRole)
}

// Person is the signed-in caller. A wallet key isn't one.
func (*Service) Person(ctx context.Context) (*idx.Identity, error) {
	if Key(ctx) != nil {
		return nil, errs.ErrWalletKeyNotAllowed
	}
	return idx.RequireIdentity(ctx)
}
