package checkouts_test

import (
	"context"
	"strings"
	"sync"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"

	checkouts "univents/internal/features/checkouts"
	"univents/internal/features/checkouts/jobs"
	"univents/models"
	"univents/ports"

	payssage "sdk/payssage"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ── External-seam fakes (the DB-backed ports use the real repos) ──────────

// fakePayssage fakes the checkout's Payssage write seam: Checkout (the
// intent creation) and CancelIntent (the Tx-2-failure safety net). Canned
// behavior per test.
type fakePayssage struct {
	mu         sync.Mutex
	checkoutFn func(walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error)
	cancelled  []uuid.UUID
	refunded   []uuid.UUID
	intentSeq  int
}

func newFakePayssage(checkoutFn func(uuid.UUID, payssage.CreateIntentRequest) (*payssage.Intent, error)) *fakePayssage {
	return &fakePayssage{checkoutFn: checkoutFn}
}

func (f *fakePayssage) Checkout(_ context.Context, walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.intentSeq++
	return f.checkoutFn(walletID, req)
}

func (f *fakePayssage) CancelIntent(_ context.Context, intentID uuid.UUID) (*payssage.Intent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelled = append(f.cancelled, intentID)
	return &payssage.Intent{ID: intentID, Status: payssage.IntentStatusCancelled}, nil
}

func (f *fakePayssage) cancelCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.cancelled)
}

func (f *fakePayssage) RefundIntent(_ context.Context, intentID uuid.UUID) (*payssage.Intent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refunded = append(f.refunded, intentID)
	return &payssage.Intent{ID: intentID, Status: payssage.IntentStatusSucceeded}, nil
}

func (f *fakePayssage) refundCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.refunded)
}

// fakeBadges records EmitForConfirmedRegistration calls (free-order badge
// emission).
type fakeBadges struct {
	mu      sync.Mutex
	emitted []uuid.UUID
}

func (f *fakeBadges) EmitForConfirmedRegistration(_ context.Context, registrationID uuid.UUID) (*models.BadgeEmission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.emitted = append(f.emitted, registrationID)
	return &models.BadgeEmission{ID: uuid.New()}, nil
}

func (f *fakeBadges) emittedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.emitted)
}

// fakeNotifier records every NOTIFY payload (kind=stock / kind=purchase).
type fakeNotifier struct {
	mu       sync.Mutex
	payloads []string
}

func (f *fakeNotifier) Notify(_ context.Context, _ string, payload string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.payloads = append(f.payloads, payload)
	return nil
}

func (f *fakeNotifier) payloadsCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.payloads...)
}

// fakeJobs records EnqueueAfter calls (the expiry and gift-email jobs).
type fakeJobs struct {
	mu       sync.Mutex
	enqueued []struct {
		job   libjobs.Job
		delay time.Duration
	}
}

func (f *fakeJobs) EnqueueAfter(_ context.Context, job libjobs.Job, delay time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enqueued = append(f.enqueued, struct {
		job   libjobs.Job
		delay time.Duration
	}{job: job, delay: delay})
	return nil
}

func (f *fakeJobs) insertCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.enqueued)
}

// giftEmailArgs returns the registration ids of every enqueued
// gifts.send_email job (the accountless gifted-recipient email).
func (f *fakeJobs) giftEmailArgs() []jobs.SendGiftEmailArgs {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []jobs.SendGiftEmailArgs
	for _, in := range f.enqueued {
		if a, ok := in.job.(jobs.SendGiftEmailArgs); ok {
			out = append(out, a)
		}
	}
	return out
}

// fakeTokens issues deterministic ws tokens.
type fakeTokens struct {
	mu     sync.Mutex
	issued []uuid.UUID
}

func (f *fakeTokens) IssueToken(_ context.Context, purchaseID, _ uuid.UUID) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issued = append(f.issued, purchaseID)
	return "ws-token-" + purchaseID.String(), time.Now().Add(10 * time.Minute), nil
}

func (f *fakeTokens) issuedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.issued)
}

// fakeActors fakes the IdentityX actor lookup seam (checkout's attendee
// resolution + gift claim). Seeded per test: byEmail maps a normalized
// email to its account's actor id (and byID the reverse); an email or id
// with no mapping has no account yet (ports.ErrActorNotFound).
type fakeActors struct {
	mu      sync.Mutex
	byEmail map[string]uuid.UUID
	byID    map[uuid.UUID]string
	// unverified accounts; every other seeded one has a verified email.
	unverified map[uuid.UUID]bool
}

func newFakeActors() *fakeActors {
	return &fakeActors{
		byEmail:    make(map[string]uuid.UUID),
		byID:       make(map[uuid.UUID]string),
		unverified: make(map[uuid.UUID]bool),
	}
}

// seedUnverified seeds an account that never proved it owns email.
func (f *fakeActors) seedUnverified(email string, id uuid.UUID) {
	f.seed(email, id)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unverified[id] = true
}

// actor builds the account as IdentityX returns it; the caller holds mu.
func (f *fakeActors) actor(id uuid.UUID, email string) *idx.Actor {
	a := &idx.Actor{ID: id, Email: &email}
	if !f.unverified[id] {
		a.VerifiedAt = new(time.Now())
	}
	return a
}

func (f *fakeActors) seed(email string, id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	email = normalizeEmail(email)
	f.byEmail[email] = id
	f.byID[id] = email
}

func (f *fakeActors) GetByEmail(_ context.Context, email string) (*idx.Actor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	email = normalizeEmail(email)
	id, ok := f.byEmail[email]
	if !ok {
		return nil, ports.ErrActorNotFound
	}
	return f.actor(id, email), nil
}

func (f *fakeActors) GetByID(_ context.Context, id uuid.UUID) (*idx.Actor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	email, ok := f.byID[id]
	if !ok {
		return nil, ports.ErrActorNotFound
	}
	return f.actor(id, email), nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ── Intent builders ────────────────────────────────────────────────────────

// pixIntent returns a pix checkout response with a QR in provider_data.
func pixIntent() *payssage.Intent {
	return &payssage.Intent{
		ID:           uuid.New(),
		Status:       payssage.IntentStatusPending,
		SellerID:     uuid.New(),
		ProviderData: []byte(`{"pix_qr_code":"000201...","pix_qr_code_base64":"iVBORw0KGgo="}`),
	}
}

// cardIntent returns a synchronous card charge: intent already succeeded
// (the purchase stays pending — only the webhook confirms, D3).
func cardIntent() *payssage.Intent {
	return &payssage.Intent{
		ID:       uuid.New(),
		Status:   payssage.IntentStatusSucceeded,
		SellerID: uuid.New(),
	}
}

// ── Input builders ─────────────────────────────────────────────────────────

func ticketLine(ticketID uuid.UUID, attendee *checkouts.Attendee) checkouts.CheckoutLine {
	return checkouts.CheckoutLine{
		ItemType: models.PurchaseItemTypeTicket,
		ItemID:   ticketID,
		Quantity: 1,
		Attendee: attendee,
	}
}

func productLine(variantID uuid.UUID, qty int) checkouts.CheckoutLine {
	return checkouts.CheckoutLine{
		ItemType: models.PurchaseItemTypeProduct,
		ItemID:   variantID,
		Quantity: qty,
	}
}

func programLine(occurrenceID uuid.UUID) checkouts.CheckoutLine {
	return checkouts.CheckoutLine{
		ItemType: models.PurchaseItemTypeProgramOccurrence,
		ItemID:   occurrenceID,
		Quantity: 1,
	}
}

func selfAttendee(userID uuid.UUID) *checkouts.Attendee {
	return &checkouts.Attendee{UserID: &userID, Email: "buyer@example.com", Name: "Jane Doe"}
}

func pixInput(lines ...checkouts.CheckoutLine) checkouts.CheckoutInput {
	return checkouts.CheckoutInput{
		PaymentMethod: "pix",
		Payer:         checkouts.Payer{Email: "buyer@example.com", IdentificationType: "CPF", IdentificationNumber: "12345678900"},
		Items:         lines,
	}
}
