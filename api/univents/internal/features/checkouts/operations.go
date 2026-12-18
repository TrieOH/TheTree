// Package checkouts is the checkouts feature: its handlers and operations.
// Build wires it.
//
// The operations serve the edition checkout (split 7 — the money path)
// and the resume read (split 5). Checkout reserves the cart and creates the
// Payssage intent in one request; the webhook receiver (split 4) and the
// expiry worker (split 7) own all status changes — checkout never
// self-approves (D3).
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

// IntentClient is the Payssage intent read seam (resume's `intent_status`).
// Satisfied by *payssage.Client (sdk/go/Payssage) and faked in tests.
type IntentClient interface {
	GetIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

// PayssageClient is the checkout's Payssage write seam: create the intent
// (post-commit), best-effort cancel it when storing the intent id back
// fails, and refund it on the organizer refund path. Satisfied by
// *payssage.Client and faked in tests.
type PayssageClient interface {
	Checkout(ctx context.Context, walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error)
	CancelIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
	RefundIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

// TokenIssuer is the one-time WS handshake token seam (split 6). Satisfied
// by *ws.Operations; transaction-aware through the shared tx runner, so the
// token + purchase commit atomically inside the checkout tx.
type TokenIssuer interface {
	IssueToken(ctx context.Context, purchaseID, userID uuid.UUID) (string, time.Time, error)
}

// ActorResolver is the IdentityX actor lookup seam (ports.ActorResolver),
// used by checkout for attendee resolution (gift buying) and the gift claim.
// Badges is the badge-emission surface the free-order path calls (a free
// ticket is confirmed at checkout, so the participant badge emits
// immediately). Satisfied by *badges.Operations.
type Badges interface {
	EmitForConfirmedRegistration(ctx context.Context, registrationID uuid.UUID) (*models.BadgeEmission, error)
}

// Notifier is the LISTEN/NOTIFY publish surface (split 6 subscribes).
// Satisfied by *database.Notifier (lib/go/database).
type Notifier interface {
	Notify(ctx context.Context, channel, payload string) error
}

// Jobs is the background-work surface: the expiry and gift-email jobs are
// enqueued inside the checkout tx, before commit, with a delay — the job
// cannot run before the purchase is visible, a failed enqueue fails the
// checkout, and a rolled-back checkout leaves a job that finds nothing and
// no-ops. Satisfied by the lib/jobs carriers.
type Jobs interface {
	EnqueueAfter(ctx context.Context, job libjobs.Job, delay time.Duration) error
}

// channelUniventsChanges is the single NOTIFY channel the store publishes
// on (contract in internal/notify).
const channelUniventsChanges = notify.Channel

type Deps struct {
	Purchases        ports.PurchaseRepo
	Editions         ports.EditionRepo
	Events           ports.EventRepo
	TicketTypes      ports.TicketTypeRepo
	Products         ports.ProductRepo // product variants (variants live on the products repo)
	Registrations    ports.RegistrationRepo
	ProductPurchases ports.ProductPurchaseRepo
	Badges           Badges
	Notifier         Notifier
	Jobs             Jobs
	Tx               database.TxRunner
	Intents          IntentClient // resume (split 5)
	Payssage         PayssageClient
	WalletID         uuid.UUID // the single platform wallet (D6)
	Tokens           TokenIssuer
	Actors           ports.ActorResolver // attendee email → account (gift buying)
	Authz            *authz.Service      // organizer orders/refund (refund plan B3)
}

type Operations struct {
	Deps

	// intentAttempts / intentRetryDelay are the resume's GetIntent budget.
	// Overridable in tests.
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

// Resume is the getCheckout payload: the purchase (flat, mirroring the WS
// snapshot shape) plus its items and the intent's status when relevant.
type Resume struct {
	Purchase     models.Purchase
	Items        []models.PurchaseItem
	IntentStatus *string
}

// sdkActors adapts the IdentityX SDK ActorService to the ActorResolver
// seam (ports.ActorResolver): the SDK surfaces "no account for this email"
// / "unknown actor" as a 404 APIError, which is mapped to
// ErrActorNotFound so the checkout logic can branch on "no account yet"
// (email-only gift) vs "verification failed" (error).
type sdkActors struct {
	actors *idx.ActorService
}

// NewSDKActorResolver wraps the IdentityX actor service for checkout's
// attendee resolution, gift claim, and the profile-badges gift claim.
// Lookups are scoped to the univents project (the client's project id).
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

// GetEditionAttendeeCount returns the number of confirmed attendees of an edition —
// the public attendee-count read (GET /editions/{id}/attendees/count), the
// storefront's "N people already registered" number. Only paid
// registrations count (status confirmed); pending reservations and
// cancelled/expired rows do not. Unknown editions are NOT_FOUND (the
// endpoint exists, the edition does not).
func (o *Operations) GetEditionAttendeeCount(ctx context.Context, editionID uuid.UUID) (int64, error) {
	_, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return 0, err
	}
	return o.Registrations.CountConfirmedByEdition(ctx, editionID)
}

// Get is the resume read: the purchase owner-scoped (the caller must be the
// purchase's purchaser_id — anything else is NOT_FOUND via the repo, no
// existence leak), its items from the availability ledger, and — only when
// the purchase is still pending and carries an intent — the intent's
// current status. Never transitions state.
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

// intentStatus fetches the intent's status with the retry budget in
// Operations (up to 3 tries by default), then degrades gracefully: on
// persistent failure it logs loudly — a resume that cannot reach Payssage
// still returns the purchase's own state, because the purchases table is
// the source of truth and `intent_status` is only a supplement.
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

// MyTicket returns the caller's active ticket for the edition — their own
// registration where attendee_user_id = caller and status is pending or
// confirmed — with its ticket type. Returns (nil, nil) when the caller
// holds none (cancelled/expired registrations do not count). Read-only;
// never transitions state. An unknown edition is NOT_FOUND (the endpoint
// exists, the edition does not).
//
// This is also the lazy gift-claim surface: a caller who holds no ticket
// under their id may be a gifted recipient who just created their account
// — if their account email matches an email-only gift in this edition, the
// registration is tied to their id (the claim) and, when confirmed, the
// deferred badge is emitted (the gift email told them to create the account
// under that email, so the email is the proof).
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

// GetEditionMyTicket is the caller's held ticket for the edition through
// MyTicket; nil when they hold none.
func (o *Operations) GetEditionMyTicket(ctx context.Context, editionID uuid.UUID) (*models.MyTicket, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	return o.MyTicket(ctx, editionID, ident.Sub.ID)
}

// claimGiftByAccountEmail claims the caller's email-only gifted
// registration in the edition, if any: the caller's account email (from
// IdentityX) is matched against active gifts (attendee_user_id NULL) and
// the registration is tied to their actor id. A confirmed claim emits the
// deferred badge. Idempotent: once claimed, the id is set and the my-ticket
// read finds the registration directly (this path no longer runs). Only a
// verified email claims: anyone can sign up with someone else's address. No
// gift → nil, nil.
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
		// The gift is paid — emit the badge that was deferred at approval
		// (EmitForConfirmedRegistration skips registrations with no
		// account; now that the id is tied, it emits + emails).
		_, err := o.Badges.EmitForConfirmedRegistration(ctx, claimed.ID)
		if err != nil {
			return nil, err
		}
	}
	return claimed, nil
}

// PurchaseAttendee is one person a ticket line was assigned to — surfaced on
// the organizer orders read so the admin can see who (besides the payer) the
// purchase covers. Gifted tickets show the recipient; the payer_email on the
// purchase identifies who gets the refund.
type PurchaseAttendee struct {
	Name  string
	Email string
}

// EditionPurchase is the organizer orders read row: the shared purchase
// shape plus its items and the ticket attendees (from registrations).
type EditionPurchase struct {
	Purchase  models.Purchase
	Items     []models.PurchaseItem
	Attendees []PurchaseAttendee
}

// ListEditionPurchasesAs is the organizer orders read (refund plan B3): every
// purchase of an edition, newest first, with items and attendee names.
// Owner/admin only — non-members 404, staff 403 (via CheckEvent).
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

	// Collect all distinct registration IDs across every ticket item so we
	// resolve attendee names/emails in one batch query instead of N+1.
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

// attendeesFromMap resolves the ticket items' registrations to attendee
// name/email (deduped — a purchase can have several ticket lines).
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

// RefundPurchaseAs initiates a full refund of an approved purchase (refund
// plan B3): owner/admin only. It calls payssage RefundIntent and returns the
// purchase — which stays `approved` until the payment.refunded webhook flips
// it (webhook-confirmed, single writer, D-2). An already-refunded purchase
// is a 409; a pending/expired/cancelled one cannot be refunded.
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
		// ok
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
	// The webhook flips the purchase to refunded; return the current state.
	return purchase, nil
}

// CreateEditionCheckout is the money path (split 7): reserve the cart and
// create the Payssage intent in one request. The response mirrors the
// shared Purchase read shape (resume == snapshot == checkout uniform) plus
// the one-time ws_token so the front can open the socket immediately.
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

// GetCheckout is the resume read: the buyer's source of truth for one
// purchase (owner-scoped — a non-owner gets 404 via Get). The response
// mirrors the split-6 WS snapshot shape so the front treats
// resume == snapshot == checkout uniformly.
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

// ListEditionPurchases is the organizer orders read (owner/admin): every
// purchase of an edition with items + attendees, through
// ListEditionPurchasesAs with the caller as the actor.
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

// RefundPurchase initiates a full refund of an approved purchase
// (owner/admin), through RefundPurchaseAs with the caller as the actor. The
// purchase stays approved until the webhook flips it. The response carries
// no items.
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
