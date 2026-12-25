package checkouts_test

import (
	"testing"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	checkouts "univents/internal/features/checkouts"
	"univents/internal/features/ws"
	"univents/internal/jobs"
	"univents/internal/testseed"
	"univents/models"

	payssage "sdk/payssage"
)

// walletID is the platform wallet the mocked payssage accepts (D6).
var walletID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

// seams are the world a checkout runs in, with a Mockio Payssage and captors
// for what the tests assert on.
type seams struct {
	*testseed.World

	payssage  checkouts.PayssageClient                        // canned Checkout per test
	cancelled matchers.ArgumentCaptor[uuid.UUID]              // CancelIntent (the Tx-2-failure safety net)
	refunds   []payssage.Refund                               // what ListRefunds answers
	refunded  matchers.ArgumentCaptor[payssage.RefundRequest] // CreateRefund
}

type checkoutFn = func(walletID uuid.UUID, req payssage.CreateIntentRequest) (*payssage.Intent, error)

// newOps wires checkout to a disposable Postgres with the real migrations,
// behind a mocked Payssage.
func newOps(t *testing.T, checkout checkoutFn) (*checkouts.Operations, *seams) {
	t.Helper()
	return opsOn(t, testseed.New(t), checkout)
}

func opsOn(t *testing.T, w *testseed.World, checkout checkoutFn) (*checkouts.Operations, *seams) {
	t.Helper()
	ctrl := mock.NewMockController(t)
	s := &seams{
		World:     w,
		payssage:  mock.Mock[checkouts.PayssageClient](ctrl),
		cancelled: mock.Captor[uuid.UUID](),
		refunded:  mock.Captor[payssage.RefundRequest](),
	}
	if checkout != nil {
		_ = mock.When(s.payssage.Checkout(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[payssage.CreateIntentRequest]())).
			ThenAnswer(func(args []any) []any {
				intent, err := checkout(args[1].(uuid.UUID), args[2].(payssage.CreateIntentRequest))
				return []any{intent, err}
			})
	}
	_ = mock.When(s.payssage.CancelIntent(mock.AnyContext(), s.cancelled.Capture())).ThenAnswer(func(args []any) []any {
		return []any{&payssage.Intent{ID: args[1].(uuid.UUID), Status: payssage.IntentStatusCancelled}, nil}
	})
	_ = mock.When(s.payssage.ListRefunds(mock.AnyContext(), mock.Any[uuid.UUID]())).ThenAnswer(func([]any) []any {
		return []any{s.refunds, nil}
	})
	_ = mock.When(s.payssage.CreateRefund(mock.AnyContext(), mock.Any[uuid.UUID](), s.refunded.Capture())).ThenAnswer(func(args []any) []any {
		return []any{&payssage.Refund{IntentID: args[1].(uuid.UUID), Status: payssage.RefundStatusPending}, nil}
	})

	sockets := ws.New(ws.Deps{DB: w.DB, Intents: s.payssage, Notifier: mock.Mock[ws.Notifier](ctrl)})
	return checkouts.New(checkouts.Deps{
		DB: w.DB, Authz: w.Authz, Badges: w.Badges, Sockets: sockets, Accounts: w.Accounts,
		Payssage: s.payssage, WalletID: walletID, Jobs: w.Jobs, Changes: w.Changes,
	}), s
}

func (s *seams) cancelCount() int { return len(s.cancelled.Values()) }
func (s *seams) refundCount() int { return len(s.refunded.Values()) }

// emittedCount is how many times a badge was emitted: each time emails it.
func (s *seams) emittedCount() int { return len(testseed.Enqueued[jobs.SendBadgeEmailArgs](s.World)) }

func (s *seams) expiries() int { return len(testseed.Enqueued[jobs.ExpirePurchaseArgs](s.World)) }

func (s *seams) issuedCount() int64 {
	return testseed.Read[int64](s.World, "SELECT count(*) FROM ws_tokens")
}

// ── Intent builders ────────────────────────────────────────────────────────

// pixIntent returns a pix checkout response with its QR.
func pixIntent() *payssage.Intent {
	return &payssage.Intent{
		ID:       uuid.New(),
		Status:   payssage.IntentStatusPending,
		SellerID: uuid.New(),
		Pix:      &payssage.Pix{QRCode: "000201...", QRCodeBase64: "iVBORw0KGgo="},
	}
}

// pixFn is the happy-path checkout: a pix intent.
func pixFn(uuid.UUID, payssage.CreateIntentRequest) (*payssage.Intent, error) {
	return pixIntent(), nil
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

func ticketLine(ticketID uuid.UUID, attendee *models.CheckoutAttendee) models.CheckoutItem {
	return models.CheckoutItem{
		ItemType: models.PurchaseItemTypeTicket,
		ItemID:   ticketID,
		Quantity: 1,
		Attendee: attendee,
	}
}

func productLine(variantID uuid.UUID, qty int) models.CheckoutItem {
	return models.CheckoutItem{
		ItemType: models.PurchaseItemTypeProduct,
		ItemID:   variantID,
		Quantity: qty,
	}
}

func programLine(occurrenceID uuid.UUID) models.CheckoutItem {
	return models.CheckoutItem{
		ItemType: models.PurchaseItemTypeProgramOccurrence,
		ItemID:   occurrenceID,
		Quantity: 1,
	}
}

func selfAttendee(userID uuid.UUID) *models.CheckoutAttendee {
	return &models.CheckoutAttendee{UserID: &userID, Email: "buyer@example.com", Name: "Jane Doe"}
}

func pixInput(lines ...models.CheckoutItem) models.CreateCheckoutRequest {
	return models.CreateCheckoutRequest{
		PaymentMethod: new(models.CheckoutPaymentMethodPix),
		Payer:         &models.CheckoutPayer{Email: "buyer@example.com", IdentificationType: "CPF", IdentificationNumber: "12345678900"},
		Items:         lines,
	}
}
