package checkouts

import (
	"context"
	"errors"
	payssage "sdk/payssage"
	"univents/errs"
	"univents/internal/accounts"
	"univents/internal/authz"
	"univents/internal/features/badges"
	"univents/internal/features/ws"
	"univents/internal/notify"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type PayssageClient interface {
	purchasing.IntentClient

	Checkout(ctx context.Context, walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error)
	CancelIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
	RefundIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

type Deps struct {
	DB       *sqlc.DB
	Tx       database.TxRunner
	Authz    *authz.Service
	Badges   *badges.Operations
	Sockets  *ws.Operations
	Accounts accounts.Finder
	Payssage PayssageClient
	WalletID uuid.UUID
	Jobs     libjobs.DelayedEnqueuer
	Changes  notify.Publisher
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// GetEditionAttendeeCount returns the number of confirmed registrations (paid
// or free) for an edition.
func (o *Operations) GetEditionAttendeeCount(ctx context.Context, editionID uuid.UUID) (int64, error) {
	_, err := o.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return 0, err
	}
	return o.DB.CountConfirmedByEdition(ctx, editionID)
}

// GetCheckout returns the caller's own purchase, its items, and (while
// pending with an intent) the current Payssage intent status.
func (o *Operations) GetCheckout(ctx context.Context, caller *idx.Identity, purchaseID uuid.UUID) (*models.CheckoutView, error) {
	purchase, err := o.DB.GetPurchaseByIDForOwner(ctx, sqlc.GetPurchaseByIDForOwnerParams{ID: purchaseID, PurchaserID: caller.Sub.ID})
	if err != nil {
		return nil, err
	}
	items, err := o.DB.ListPurchaseItemsByPurchase(ctx, purchaseID)
	if err != nil {
		return nil, err
	}
	return &models.CheckoutView{
		PurchaseView: purchasing.View(purchase, items),
		IntentStatus: purchasing.IntentStatus(ctx, o.Payssage, purchase),
	}, nil
}

// GetEditionMyTicket returns the caller's active (pending or confirmed)
// ticket for the edition, or (nil, nil) when they hold none. If the caller
// has no ticket under their ID, it lazily claims any matching email-only gift
// and emits a deferred badge when confirmed.
func (o *Operations) GetEditionMyTicket(ctx context.Context, caller *idx.Identity, editionID uuid.UUID) (*models.MyTicket, error) {
	_, err := o.DB.GetEditionByID(ctx, editionID)
	if err != nil {
		return nil, err
	}

	reg, err := o.DB.GetActiveByEditionAndAttendee(ctx, sqlc.GetActiveByEditionAndAttendeeParams{EditionID: editionID, AttendeeUserID: &caller.Sub.ID})
	if errors.Is(err, database.ErrNotFound) {
		reg, err = o.claimGiftByAccountEmail(ctx, editionID, caller.Sub.ID)
	}
	if err != nil {
		return nil, err
	}
	if reg == nil {
		//nolint:nilnil // no ticket is a normal state (front falls back to the buy flow)
		return nil, nil
	}

	ticketType, err := o.DB.GetTicketTypeByID(ctx, reg.TicketTypeID)
	if err != nil {
		return nil, err
	}
	return &models.MyTicket{
		RegistrationID: reg.ID,
		TicketType:     *ticketType,
		Status:         reg.Status,
	}, nil
}

// claimGiftByAccountEmail ties an unclaimed email-only gift in the edition to
// the caller's ID when their IdentityX email is verified, and emits the
// deferred badge if confirmed. It is nil when there is nothing to claim.
func (o *Operations) claimGiftByAccountEmail(ctx context.Context, editionID, userID uuid.UUID) (*models.Registration, error) {
	actor, err := o.Accounts.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, accounts.ErrNotFound) {
			//nolint:nilnil // unknown actor — nothing to claim by
			return nil, nil
		}
		return nil, err
	}
	email := accounts.VerifiedEmail(actor)
	if email == "" {
		//nolint:nilnil // no verified email on the account — cannot match a gift
		return nil, nil
	}

	claimed, err := o.DB.ClaimRegistrationByEmail(ctx, sqlc.ClaimRegistrationByEmailParams{EditionID: editionID, AttendeeEmail: email, AttendeeUserID: &userID})
	if err != nil || claimed == nil {
		return nil, err
	}
	_, err = o.Badges.EmitForConfirmedRegistration(ctx, claimed.ID)
	return claimed, err
}

func (o *Operations) ListEditionPurchases(ctx context.Context, editionID uuid.UUID) ([]models.EditionPurchaseView, error) {
	_, err := o.Authz.Edition(ctx, editionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	purchases, err := o.DB.ListPurchasesByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	items, err := purchasing.Items(ctx, o.DB, purchases)
	if err != nil {
		return nil, err
	}
	attendees, err := o.attendees(ctx, items)
	if err != nil {
		return nil, err
	}

	out := make([]models.EditionPurchaseView, 0, len(purchases))
	for i := range purchases {
		p := &purchases[i]
		view := models.EditionPurchaseView{
			PurchaseID:       p.ID,
			EditionID:        p.EditionID,
			Status:           p.Status,
			StatusReason:     p.StatusReason,
			TotalCents:       p.TotalCents,
			Currency:         p.Currency,
			PaymentMethod:    p.PaymentMethod,
			PayerEmail:       p.PayerEmail,
			PayssageIntentID: p.PayssageIntentID,
			ExpiresAt:        p.ExpiresAt,
			CreatedAt:        &p.CreatedAt,
			Items:            purchasing.ItemViews(items[p.ID]),
			Attendees:        []models.PurchaseAttendeeView{},
		}
		for _, id := range registrationIDs(items[p.ID]) {
			if attendee, ok := attendees[id]; ok {
				view.Attendees = append(view.Attendees, attendee)
			}
		}
		out = append(out, view)
	}
	return out, nil
}

// attendees are the people the purchases' tickets were assigned to, by
// registration ID.
func (o *Operations) attendees(ctx context.Context, items map[uuid.UUID][]models.PurchaseItem) (map[uuid.UUID]models.PurchaseAttendeeView, error) {
	ids := make([]uuid.UUID, 0, len(items))
	for _, list := range items {
		ids = append(ids, registrationIDs(list)...)
	}
	if len(ids) == 0 {
		return map[uuid.UUID]models.PurchaseAttendeeView{}, nil
	}
	registrations, err := o.DB.ListRegistrationsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]models.PurchaseAttendeeView, len(registrations))
	for _, reg := range registrations {
		out[reg.ID] = models.PurchaseAttendeeView{Name: reg.AttendeeName, Email: reg.AttendeeEmail}
	}
	return out, nil
}

// registrationIDs are the registrations a purchase's ticket lines made; the
// schema allows one line for each.
func registrationIDs(items []models.PurchaseItem) []uuid.UUID {
	var out []uuid.UUID
	for _, item := range items {
		if item.ItemType == models.PurchaseItemTypeTicket && item.RegistrationID != nil {
			out = append(out, *item.RegistrationID)
		}
	}
	return out
}

// RefundPurchase initiates a full refund of an approved paid purchase
// (admin/owner only). The purchase remains approved until the payment.refunded
// webhook transitions it.
func (o *Operations) RefundPurchase(ctx context.Context, purchaseID uuid.UUID) (*models.PurchaseView, error) {
	purchase, err := o.DB.GetPurchaseByID(ctx, purchaseID)
	if err != nil {
		return nil, err
	}
	_, err = o.Authz.Edition(ctx, purchase.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	switch purchase.Status {
	case models.PurchaseStatusApproved:
	case models.PurchaseStatusRefunded:
		return nil, errs.ErrAlreadyRefunded
	default:
		return nil, &errs.PurchaseStatusError{PurchaseStatus: string(purchase.Status)}
	}
	if purchase.PayssageIntentID == nil {
		return nil, errs.ErrFreeOrderRefund
	}

	_, err = o.Payssage.RefundIntent(ctx, *purchase.PayssageIntentID)
	if err != nil {
		return nil, mapPayssageError(err)
	}
	return new(purchasing.View(purchase, nil)), nil
}
