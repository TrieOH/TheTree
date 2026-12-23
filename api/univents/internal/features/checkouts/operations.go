package checkouts

import (
	"context"
	"errors"
	"log/slog"
	payssage "sdk/payssage"
	"strings"
	"time"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/notify"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// defaultIntentAttempts / defaultIntentRetryDelay are the resume's intent
// fetch budget: up to 3 tries with a short pause, then degrade gracefully
// (a Payssage blip must not fail the source-of-truth read).
const (
	defaultIntentAttempts   = 3
	defaultIntentRetryDelay = 250 * time.Millisecond
)

type IntentClient interface {
	GetIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

type PayssageClient interface {
	Checkout(ctx context.Context, walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error)
	CancelIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
	RefundIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

type TokenIssuer interface {
	IssueToken(ctx context.Context, purchaseID, userID uuid.UUID) (string, time.Time, error)
}

type Badges interface {
	EmitForConfirmedRegistration(ctx context.Context, registrationID uuid.UUID) (*models.BadgeEmission, error)
}

type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

type Jobs interface {
	EnqueueAfter(ctx context.Context, job libjobs.Job, delay time.Duration) error
}

const channelUniventsChanges = notify.Channel

type Deps struct {
	Purchases        ports.PurchaseRepo
	Editions         ports.EditionRepo
	Events           ports.EventRepo
	TicketTypes      ports.TicketTypeRepo
	Products         ports.ProductRepo
	Registrations    ports.RegistrationRepo
	ProductPurchases ports.ProductPurchaseRepo
	Badges           Badges
	Notifier         Notifier
	Jobs             Jobs
	Tx               database.TxRunner
	Intents          IntentClient
	Payssage         PayssageClient
	WalletID         uuid.UUID
	Tokens           TokenIssuer
	Actors           ports.ActorResolver
	Authz            *authz.Service
}

type Operations struct {
	Deps

	intentAttempts   int
	intentRetryDelay time.Duration
}

func New(d Deps) *Operations {
	return &Operations{
		Deps:             d,
		intentAttempts:   defaultIntentAttempts,
		intentRetryDelay: defaultIntentRetryDelay,
	}
}

// SetIntentRetry overrides the intent-status retry budget. Test-only.
func (o *Operations) SetIntentRetry(attempts int, delay time.Duration) {
	o.intentAttempts = attempts
	o.intentRetryDelay = delay
}

type Resume struct {
	Purchase     models.Purchase
	Items        []models.PurchaseItem
	IntentStatus *string
}

type sdkActors struct {
	actors *idx.ActorService
}

// NewSDKActorResolver adapts the IdentityX ActorService to ports.ActorResolver,
// mapping 404 responses to ports.ErrActorNotFound.
func NewSDKActorResolver(actors *idx.ActorService) ports.ActorResolver {
	return &sdkActors{actors: actors}
}

func (s *sdkActors) GetByEmail(ctx context.Context, email string) (*idx.Actor, error) {
	actor, err := s.actors.GetByEmail(ctx, email)
	if err != nil {
		if idx.IsNotFound(err) {
			return nil, ports.ErrActorNotFound
		}
		return nil, err
	}
	return actor, nil
}

func (s *sdkActors) GetByID(ctx context.Context, id uuid.UUID) (*idx.Actor, error) {
	actor, err := s.actors.GetByID(ctx, id)
	if err != nil {
		if idx.IsNotFound(err) {
			return nil, ports.ErrActorNotFound
		}
		return nil, err
	}
	return actor, nil
}

// GetEditionAttendeeCount returns the number of confirmed registrations (paid
// or free) for an edition.
func (o *Operations) GetEditionAttendeeCount(ctx context.Context, editionID uuid.UUID) (int64, error) {
	_, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return 0, err
	}
	return o.Registrations.CountConfirmedByEdition(ctx, editionID)
}

// Get returns the owner-scoped purchase, its items, and (while pending with an
// intent) the current Payssage intent status.
func (o *Operations) Get(ctx context.Context, purchaseID, purchaserID uuid.UUID) (*Resume, error) {
	purchase, err := o.Purchases.GetByIDForOwner(ctx, purchaseID, purchaserID)
	if err != nil {
		return nil, err
	}
	items, err := o.Purchases.ListItemsByPurchase(ctx, purchaseID)
	if err != nil {
		return nil, err
	}

	resume := &Resume{Purchase: *purchase, Items: items}
	if purchase.Status == models.PurchaseStatusPending && purchase.PayssageIntentID != nil {
		resume.IntentStatus = o.intentStatus(ctx, *purchase.PayssageIntentID)
	}
	return resume, nil
}

// intentStatus fetches the Payssage intent status with retries, degrading to
// nil on persistent failure so the purchase read still succeeds.
func (o *Operations) intentStatus(ctx context.Context, intentID uuid.UUID) *string {
	var lastErr error
	for attempt := 1; attempt <= o.intentAttempts; attempt++ {
		intent, err := o.Intents.GetIntent(ctx, intentID)
		if err == nil {
			return new(string(intent.Status))
		}
		lastErr = err
		if attempt < o.intentAttempts {
			select {
			case <-ctx.Done():
				telemetry.Log().WarnContext(ctx, "checkouts: intent status fetch cancelled",
					slog.String("intent_id", intentID.String()),
					telemetry.Err(ctx.Err()))
				return nil
			case <-time.After(o.intentRetryDelay):
			}
		}
	}
	telemetry.Log().ErrorContext(ctx, "checkouts: intent status unavailable after retries — degrading (purchases table remains the source of truth)",
		slog.String("intent_id", intentID.String()),
		slog.Int("attempts", o.intentAttempts),
		telemetry.Err(lastErr))
	return nil
}

// MyTicket returns the caller's active (pending or confirmed) ticket for the
// edition, or (nil, nil) when they hold none. If the caller has no ticket
// under their ID, it lazily claims any matching email-only gift and emits a
// deferred badge when confirmed.
func (o *Operations) MyTicket(ctx context.Context, editionID, userID uuid.UUID) (*models.MyTicket, error) {
	_, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}

	reg, err := o.activeRegistrationFor(ctx, editionID, userID)
	if err != nil {
		return nil, err
	}
	if reg == nil {
		reg, err = o.claimGiftByAccountEmail(ctx, editionID, userID)
		if err != nil {
			return nil, err
		}
		if reg == nil {
			//nolint:nilnil // no ticket is a normal state (front falls back to the buy flow)
			return nil, nil
		}
	}

	ticketType, err := o.TicketTypes.GetByID(ctx, reg.TicketTypeID)
	if err != nil {
		return nil, err
	}
	return &models.MyTicket{
		RegistrationID: reg.ID,
		TicketType:     *ticketType,
		Status:         reg.Status,
	}, nil
}

func (o *Operations) GetEditionMyTicket(ctx context.Context, editionID uuid.UUID) (*models.MyTicket, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.MyTicket(ctx, editionID, ident.Sub.ID)
}

// claimGiftByAccountEmail ties an unclaimed email-only gift in the edition to
// the caller's ID when their IdentityX email is verified, and emits the
// deferred badge if confirmed.
func (o *Operations) claimGiftByAccountEmail(ctx context.Context, editionID, userID uuid.UUID) (*models.Registration, error) {
	actor, err := o.Actors.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ports.ErrActorNotFound) {
			//nolint:nilnil // unknown actor — nothing to claim by
			return nil, nil
		}
		return nil, err
	}
	if actor.Email == nil || actor.VerifiedAt == nil {
		//nolint:nilnil // no verified email on the account — cannot match a gift
		return nil, nil
	}
	email := strings.TrimSpace(strings.ToLower(*actor.Email))
	if email == "" {
		//nolint:nilnil // empty email — cannot match a gift
		return nil, nil
	}

	claimed, err := o.Registrations.ClaimByAttendeeEmail(ctx, editionID, email, userID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			//nolint:nilnil // no active gift for this email — a normal state
			return nil, nil
		}
		return nil, err
	}

	if claimed.Status == models.RegistrationStatusConfirmed {
		_, err := o.Badges.EmitForConfirmedRegistration(ctx, claimed.ID)
		if err != nil {
			return nil, err
		}
	}
	return claimed, nil
}

type PurchaseAttendee struct {
	Name  string
	Email string
}

type EditionPurchase struct {
	Purchase  models.Purchase
	Items     []models.PurchaseItem
	Attendees []PurchaseAttendee
}

func (o *Operations) ListEditionPurchasesAs(ctx context.Context, actorID, editionID uuid.UUID) ([]EditionPurchase, error) {
	edition, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.EventFor(ctx, actorID, edition.EventID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	purchases, err := o.Purchases.ListByEdition(ctx, editionID)
	if err != nil {
		return nil, err
	}
	if len(purchases) == 0 {
		return []EditionPurchase{}, nil
	}

	purchaseIDs := make([]uuid.UUID, len(purchases))
	for i, p := range purchases {
		purchaseIDs[i] = p.ID
	}
	itemsByPurchase, err := o.Purchases.ListItemsByPurchases(ctx, purchaseIDs)
	if err != nil {
		return nil, err
	}

	seenReg := make(map[uuid.UUID]struct{})
	regIDs := make([]uuid.UUID, 0)
	for _, items := range itemsByPurchase {
		for _, item := range items {
			if item.ItemType != models.PurchaseItemTypeTicket || item.RegistrationID == nil {
				continue
			}
			if _, ok := seenReg[*item.RegistrationID]; !ok {
				seenReg[*item.RegistrationID] = struct{}{}
				regIDs = append(regIDs, *item.RegistrationID)
			}
		}
	}
	regsByID, err := o.Registrations.ListByIDs(ctx, regIDs)
	if err != nil {
		return nil, err
	}

	out := make([]EditionPurchase, 0, len(purchases))
	for _, p := range purchases {
		items := itemsByPurchase[p.ID]
		out = append(out, EditionPurchase{
			Purchase:  p,
			Items:     items,
			Attendees: attendeesFromMap(items, regsByID),
		})
	}
	return out, nil
}

func attendeesFromMap(items []models.PurchaseItem, regsByID map[uuid.UUID]models.Registration) []PurchaseAttendee {
	var out []PurchaseAttendee
	seen := make(map[uuid.UUID]bool)
	for _, item := range items {
		if item.ItemType != models.PurchaseItemTypeTicket || item.RegistrationID == nil {
			continue
		}
		if seen[*item.RegistrationID] {
			continue
		}
		seen[*item.RegistrationID] = true
		if reg, ok := regsByID[*item.RegistrationID]; ok {
			out = append(out, PurchaseAttendee{Name: reg.AttendeeName, Email: reg.AttendeeEmail})
		}
	}
	return out
}

// RefundPurchaseAs initiates a full refund of an approved paid purchase
// (admin/owner only). The purchase remains approved until the payment.refunded
// webhook transitions it.
func (o *Operations) RefundPurchaseAs(ctx context.Context, actorID, purchaseID uuid.UUID) (*models.Purchase, error) {
	purchase, err := o.Purchases.GetByID(ctx, purchaseID)
	if err != nil {
		return nil, err
	}
	edition, err := o.Editions.GetByID(ctx, purchase.EditionID)
	if err != nil {
		return nil, err
	}
	err = o.Authz.EventFor(ctx, actorID, edition.EventID, models.EventMemberRoleAdmin)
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
	return purchase, nil
}

func (o *Operations) CreateEditionCheckout(ctx context.Context, editionID uuid.UUID, body models.CreateCheckoutRequest) (*models.CheckoutResultView, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}

	res, err := o.Checkout(ctx, editionID, ident.Sub.ID, toCheckoutInput(&body))
	if err != nil {
		return nil, err
	}

	return &models.CheckoutResultView{
		PurchaseID:       res.PurchaseID,
		EditionID:        res.EditionID,
		Status:           res.Status,
		StatusReason:     res.StatusReason,
		TotalCents:       res.TotalCents,
		Currency:         res.Currency,
		PaymentMethod:    res.PaymentMethod,
		PayssageIntentID: res.PayssageIntentID,
		QRCode:           res.QRCode,
		QRCodeBase64:     res.QRCodeBase64,
		ExpiresAt:        res.ExpiresAt,
		CreatedAt:        &res.CreatedAt,
		Items:            toItems(res.Items),
		WsToken:          res.WsToken,
		WsTokenExpiresAt: &res.WsTokenExpiresAt,
	}, nil
}

func toCheckoutInput(body *models.CreateCheckoutRequest) CheckoutInput {
	var paymentMethod models.CheckoutPaymentMethod
	if body.PaymentMethod != nil {
		paymentMethod = *body.PaymentMethod
	}
	payer := Payer{}
	if body.Payer != nil {
		payer = Payer{
			Email:                body.Payer.Email,
			IdentificationType:   body.Payer.IdentificationType,
			IdentificationNumber: body.Payer.IdentificationNumber,
		}
	}
	in := CheckoutInput{
		PaymentMethod:   paymentMethod,
		CardToken:       body.CardToken,
		PaymentMethodID: body.PaymentMethodID,
		Installments:    body.Installments,
		IssuerID:        body.IssuerID,
		Payer:           payer,
		Items:           make([]CheckoutLine, 0, len(body.Items)),
	}
	for _, item := range body.Items {
		line := CheckoutLine{
			ItemType: item.ItemType,
			ItemID:   item.ItemID,
			Quantity: item.Quantity,
		}
		if item.Attendee != nil {
			line.Attendee = &Attendee{
				UserID: item.Attendee.UserID,
				Email:  item.Attendee.Email,
				Name:   item.Attendee.Name,
			}
		}
		in.Items = append(in.Items, line)
	}
	return in
}

func (o *Operations) GetCheckout(ctx context.Context, purchaseID uuid.UUID) (*models.CheckoutView, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	res, err := o.Get(ctx, purchaseID, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	return &models.CheckoutView{
		PurchaseID:       res.Purchase.ID,
		EditionID:        res.Purchase.EditionID,
		Status:           res.Purchase.Status,
		StatusReason:     res.Purchase.StatusReason,
		TotalCents:       res.Purchase.TotalCents,
		Currency:         res.Purchase.Currency,
		PaymentMethod:    res.Purchase.PaymentMethod,
		PayssageIntentID: res.Purchase.PayssageIntentID,
		QRCode:           res.Purchase.QRCode,
		QRCodeBase64:     res.Purchase.QRCodeBase64,
		ExpiresAt:        res.Purchase.ExpiresAt,
		CreatedAt:        &res.Purchase.CreatedAt,
		Items:            toItems(res.Items),
		IntentStatus:     res.IntentStatus,
	}, nil
}

func toItems(items []models.PurchaseItem) []models.PurchaseItemView {
	out := make([]models.PurchaseItemView, 0, len(items))
	for _, item := range items {
		out = append(out, models.PurchaseItemView{
			ItemType:       item.ItemType,
			ItemID:         item.ItemID,
			Quantity:       item.Quantity,
			UnitPriceCents: item.UnitPriceCents,
		})
	}
	return out
}

func (o *Operations) ListEditionPurchases(ctx context.Context, editionID uuid.UUID) ([]models.EditionPurchaseView, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := o.ListEditionPurchasesAs(ctx, ident.Sub.ID, editionID)
	if err != nil {
		return nil, err
	}
	data := make([]models.EditionPurchaseView, 0, len(rows))
	for _, row := range rows {
		attendees := make([]models.PurchaseAttendeeView, 0, len(row.Attendees))
		for _, a := range row.Attendees {
			attendees = append(attendees, models.PurchaseAttendeeView{Name: a.Name, Email: a.Email})
		}
		data = append(data, models.EditionPurchaseView{
			PurchaseID:       row.Purchase.ID,
			EditionID:        row.Purchase.EditionID,
			Status:           row.Purchase.Status,
			StatusReason:     row.Purchase.StatusReason,
			TotalCents:       row.Purchase.TotalCents,
			Currency:         row.Purchase.Currency,
			PaymentMethod:    row.Purchase.PaymentMethod,
			PayerEmail:       row.Purchase.PayerEmail,
			PayssageIntentID: row.Purchase.PayssageIntentID,
			CreatedAt:        &row.Purchase.CreatedAt,
			Items:            toItems(row.Items),
			Attendees:        attendees,
		})
	}
	return data, nil
}

func (o *Operations) RefundPurchase(ctx context.Context, purchaseID uuid.UUID) (*models.PurchaseView, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	purchase, err := o.RefundPurchaseAs(ctx, ident.Sub.ID, purchaseID)
	if err != nil {
		return nil, err
	}
	return &models.PurchaseView{
		PurchaseID:       purchase.ID,
		EditionID:        purchase.EditionID,
		Status:           purchase.Status,
		StatusReason:     purchase.StatusReason,
		TotalCents:       purchase.TotalCents,
		Currency:         purchase.Currency,
		PaymentMethod:    purchase.PaymentMethod,
		PayssageIntentID: purchase.PayssageIntentID,
		PayerEmail:       purchase.PayerEmail,
		QRCode:           purchase.QRCode,
		QRCodeBase64:     purchase.QRCodeBase64,
		ExpiresAt:        purchase.ExpiresAt,
		CreatedAt:        &purchase.CreatedAt,
		Items:            []models.PurchaseItemView{},
	}, nil
}
