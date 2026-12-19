package checkouts_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	checkouts "univents/internal/features/checkouts"
	"univents/internal/features/checkouts/jobs"
	"univents/models"
	"univents/ports"

	payssage "sdk/payssage"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ── External seams (the DB-backed ports use the real repos) ──────────────

// seams are Mockio mocks of the checkout's non-DB seams, with captors for
// what the tests assert on.
type seams struct {
	payssage checkouts.PayssageClient // canned Checkout per test
	badges   checkouts.Badges
	notifier checkouts.Notifier
	jobs     checkouts.Jobs
	tokens   checkouts.TokenIssuer
	actors   ports.ActorResolver // seeded per test with seedActor

	cancelled matchers.ArgumentCaptor[uuid.UUID]   // CancelIntent (the Tx-2-failure safety net)
	refunded  matchers.ArgumentCaptor[uuid.UUID]   // RefundIntent
	emitted   matchers.ArgumentCaptor[uuid.UUID]   // free-order badge emissions
	issued    matchers.ArgumentCaptor[uuid.UUID]   // ws tokens, by purchase
	payloads  matchers.ArgumentCaptor[string]      // NOTIFY payloads (kind=stock / kind=purchase)
	enqueued  matchers.ArgumentCaptor[libjobs.Job] // the expiry and gift-email jobs

	// emails and ids with an account; any other has none.
	emails map[string]bool
	ids    map[uuid.UUID]bool
}

func newSeams(t *testing.T, checkoutFn func(walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error)) *seams {
	t.Helper()
	ctrl := mock.NewMockController(t)
	s := &seams{
		payssage:  mock.Mock[checkouts.PayssageClient](ctrl),
		badges:    mock.Mock[checkouts.Badges](ctrl),
		notifier:  mock.Mock[checkouts.Notifier](ctrl),
		jobs:      mock.Mock[checkouts.Jobs](ctrl),
		tokens:    mock.Mock[checkouts.TokenIssuer](ctrl),
		actors:    mock.Mock[ports.ActorResolver](ctrl),
		cancelled: mock.Captor[uuid.UUID](),
		refunded:  mock.Captor[uuid.UUID](),
		emitted:   mock.Captor[uuid.UUID](),
		issued:    mock.Captor[uuid.UUID](),
		payloads:  mock.Captor[string](),
		enqueued:  mock.Captor[libjobs.Job](),
		emails:    map[string]bool{},
		ids:       map[uuid.UUID]bool{},
	}

	if checkoutFn != nil {
		_ = mock.When(s.payssage.Checkout(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[payssage.CreateIntentRequest]())).
			ThenAnswer(func(args []any) []any {
				intent, err := checkoutFn(args[1].(uuid.UUID), args[2].(payssage.CreateIntentRequest))
				return []any{intent, err}
			})
	}
	_ = mock.When(s.payssage.CancelIntent(mock.AnyContext(), s.cancelled.Capture())).ThenAnswer(func(args []any) []any {
		return []any{&payssage.Intent{ID: args[1].(uuid.UUID), Status: payssage.IntentStatusCancelled}, nil}
	})
	_ = mock.When(s.payssage.RefundIntent(mock.AnyContext(), s.refunded.Capture())).ThenAnswer(func(args []any) []any {
		return []any{&payssage.Intent{ID: args[1].(uuid.UUID), Status: payssage.IntentStatusSucceeded}, nil}
	})
	_ = mock.When(s.badges.EmitForConfirmedRegistration(mock.AnyContext(), s.emitted.Capture())).ThenAnswer(func([]any) []any {
		return []any{&models.BadgeEmission{ID: uuid.New()}, nil}
	})
	_ = mock.When(s.notifier.Notify(mock.AnyContext(), mock.Any[string](), s.payloads.Capture())).ThenReturn(nil)
	_ = mock.When(s.jobs.EnqueueAfter(mock.AnyContext(), s.enqueued.Capture(), mock.Any[time.Duration]())).ThenReturn(nil)
	_ = mock.When(s.tokens.IssueToken(mock.AnyContext(), s.issued.Capture(), mock.Any[uuid.UUID]())).ThenAnswer(func(args []any) []any {
		return []any{"ws-token-" + args[1].(uuid.UUID).String(), time.Now().Add(10 * time.Minute), nil}
	})

	// No account for what was never seeded. Mockio answers with the first
	// stub that matches, so these only match the unseeded, and the seeds
	// registered later still answer.
	unseededEmail := mock.CreateMatcher[string]("an email with no account", func(_ []any, email string) bool {
		return !s.emails[normalizeEmail(email)]
	})
	unseededID := mock.CreateMatcher[uuid.UUID]("an id with no account", func(_ []any, id uuid.UUID) bool {
		return !s.ids[id]
	})
	_ = mock.When(s.actors.GetByEmail(mock.AnyContext(), unseededEmail())).ThenReturn(nil, ports.ErrActorNotFound)
	_ = mock.When(s.actors.GetByID(mock.AnyContext(), unseededID())).ThenReturn(nil, ports.ErrActorNotFound)
	return s
}

// seedActor gives email an IdentityX account with a verified email.
func (s *seams) seedActor(email string, id uuid.UUID) { s.account(email, id, true) }

// seedUnverifiedActor gives email an account that never proved it owns it.
func (s *seams) seedUnverifiedActor(email string, id uuid.UUID) { s.account(email, id, false) }

func (s *seams) account(email string, id uuid.UUID, verified bool) {
	email = normalizeEmail(email)
	s.emails[email] = true
	s.ids[id] = true
	actor := func([]any) []any {
		a := &idx.Actor{ID: id, Email: &email}
		if verified {
			a.VerifiedAt = new(time.Now())
		}
		return []any{a, nil}
	}
	sameEmail := mock.CreateMatcher[string]("the email "+email, func(_ []any, got string) bool {
		return normalizeEmail(got) == email
	})
	_ = mock.When(s.actors.GetByEmail(mock.AnyContext(), sameEmail())).ThenAnswer(actor)
	_ = mock.When(s.actors.GetByID(mock.AnyContext(), mock.Equal(id))).ThenAnswer(actor)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *seams) cancelCount() int  { return len(s.cancelled.Values()) }
func (s *seams) refundCount() int  { return len(s.refunded.Values()) }
func (s *seams) emittedCount() int { return len(s.emitted.Values()) }
func (s *seams) issuedCount() int  { return len(s.issued.Values()) }
func (s *seams) insertCount() int  { return len(s.enqueued.Values()) }

func (s *seams) payloadsCopy() []string { return append([]string(nil), s.payloads.Values()...) }

// giftEmailArgs returns every enqueued gifts.send_email job (the
// accountless gifted-recipient email).
func (s *seams) giftEmailArgs() []jobs.SendGiftEmailArgs {
	var out []jobs.SendGiftEmailArgs
	for _, job := range s.enqueued.Values() {
		if a, ok := job.(jobs.SendGiftEmailArgs); ok {
			out = append(out, a)
		}
	}
	return out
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
