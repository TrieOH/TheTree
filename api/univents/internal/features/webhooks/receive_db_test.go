package webhooks_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/features/checkouts/jobs"
	webhooks "univents/internal/features/webhooks"
	"univents/internal/sqlc"
	"univents/internal/testrepos"
	"univents/models"
)

// badgeCalls holds the registration ids the Badges mock got (the real
// badge machinery needs the full badge_emissions DB; here we assert the
// calls happened with the right registration ids).
type badgeCalls struct {
	emitted matchers.ArgumentCaptor[uuid.UUID]
	revoked matchers.ArgumentCaptor[uuid.UUID]
}

func (b badgeCalls) ids() []uuid.UUID        { return b.emitted.Values() }
func (b badgeCalls) revokedIDs() []uuid.UUID { return b.revoked.Values() }

func recordBadges(t *testing.T) (webhooks.Badges, badgeCalls) {
	t.Helper()
	badges := mock.Mock[webhooks.Badges](mock.NewMockController(t))
	calls := badgeCalls{emitted: mock.Captor[uuid.UUID](), revoked: mock.Captor[uuid.UUID]()}
	_ = mock.When(badges.EmitForConfirmedRegistration(mock.AnyContext(), calls.emitted.Capture())).ThenAnswer(func([]any) []any {
		return []any{&models.BadgeEmission{ID: uuid.New()}, nil}
	})
	_ = mock.When(badges.RevokeForRegistration(mock.AnyContext(), calls.revoked.Capture(), mock.Any[string]())).ThenReturn(nil)
	return badges, calls
}

// recordJobs is a Jobs whose captor holds every enqueued job (the
// gifted-ticket email enqueue).
func recordJobs(t *testing.T) (webhooks.Jobs, matchers.ArgumentCaptor[libjobs.Job]) {
	t.Helper()
	jobs := mock.Mock[webhooks.Jobs](mock.NewMockController(t))
	enqueued := mock.Captor[libjobs.Job]()
	_ = mock.When(jobs.EnqueueAfter(mock.AnyContext(), enqueued.Capture(), mock.Any[time.Duration]())).ThenReturn(nil)
	return jobs, enqueued
}

type dbFixture struct {
	editionID uuid.UUID
	ticketID  uuid.UUID
	variantID uuid.UUID
}

func seedDBFixture(t *testing.T, q *sqlc.Queries) dbFixture {
	t.Helper()
	ctx := context.Background()

	event, err := q.CreateEvent(ctx, sqlc.CreateEventParams{
		OwnerID:  uuid.New(),
		FullName: "DB Seed Event",
		Slug:     "db-seed-" + uuid.New().String()[:8],
		Status:   string(models.EventStatusActive),
	})
	if err != nil {
		t.Fatalf("seed event: %v", err)
	}
	edition, err := q.CreateEdition(ctx, sqlc.CreateEditionParams{
		EventID:     event.ID,
		EditionName: "DB Seed Edition",
		Slug:        "db-seed-ed-" + uuid.New().String()[:8],
		StartsAt:    time.Now().Add(-time.Hour),
		EndsAt:      time.Now().Add(24 * time.Hour),
		CreatedBy:   event.OwnerID,
	})
	if err != nil {
		t.Fatalf("seed edition: %v", err)
	}
	ticket, err := q.CreateTicketType(ctx, sqlc.CreateTicketTypeParams{
		EditionID:   edition.ID,
		Name:        "Standard",
		AccessLevel: 0,
		Price:       1000,
		MaxQuantity: new(int(10)),
	})
	if err != nil {
		t.Fatalf("seed ticket: %v", err)
	}
	product, err := q.CreateProduct(ctx, sqlc.CreateProductParams{
		EditionID:  edition.ID,
		VendorCode: "P-" + uuid.New().String()[:8],
	})
	if err != nil {
		t.Fatalf("seed product: %v", err)
	}
	variant, err := q.CreateProductVariant(ctx, sqlc.CreateProductVariantParams{
		EditionID:  edition.ID,
		ProductID:  product.ID,
		VendorCode: "V-" + uuid.New().String()[:8],
		Name:       "T-Shirt",
		Price:      5000,
		Stock:      new(int(5)),
	})
	if err != nil {
		t.Fatalf("seed variant: %v", err)
	}
	return dbFixture{edition.ID, ticket.ID, variant.ID}
}

// pendingPurchaseSeed is the set of rows a split-7 checkout would create.
type pendingPurchaseSeed struct {
	purchaseID uuid.UUID
	regID      uuid.UUID
	ppID       uuid.UUID
	intentID   uuid.UUID
}

// seedPendingPurchase creates a pending purchase with one item of each type
// and its materialized rows (D4), exactly as split 7 checkout will — in one
// tx.
func seedPendingPurchase(t *testing.T, r *testrepos.Repos, fx dbFixture, runner database.TxRunner) pendingPurchaseSeed {
	t.Helper()
	ctx := context.Background()
	purchaserID := uuid.New()
	intentID := uuid.New()
	jobID := int64(99) // a legacy river expiry job id; nothing reads it now
	var seed pendingPurchaseSeed
	seed.intentID = intentID

	err := runner.WithinTx(ctx, func(ctx context.Context) error {
		p, err := r.Purchases.CreatePurchase(ctx, &models.Purchase{
			EditionID:        fx.editionID,
			PurchaserID:      purchaserID,
			Status:           models.PurchaseStatusPending,
			TotalCents:       6000,
			Currency:         "BRL",
			ExpiresAt:        time.Now().Add(10 * time.Minute),
			PayssageIntentID: &intentID,
			RiverJobID:       &jobID,
		})
		if err != nil {
			return err
		}
		seed.purchaseID = p.ID

		reg, err := r.Registrations.Create(ctx, &models.Registration{
			EditionID:      fx.editionID,
			TicketTypeID:   fx.ticketID,
			PurchaserID:    purchaserID,
			AttendeeUserID: &purchaserID,
			AttendeeEmail:  "buyer@example.com",
			AttendeeName:   "Buyer",
			Status:         models.RegistrationStatusPending,
		})
		if err != nil {
			return err
		}
		seed.regID = reg.ID

		pp, err := r.Products.CreateProductPurchase(ctx, &models.ProductPurchase{
			EditionID:      fx.editionID,
			VariantID:      fx.variantID,
			PurchaserID:    purchaserID,
			RegistrationID: &reg.ID,
			Quantity:       1,
			Status:         models.ProductPurchaseStatusPending,
		})
		if err != nil {
			return err
		}
		seed.ppID = pp.ID

		for _, item := range []*models.PurchaseItem{
			{ItemType: models.PurchaseItemTypeTicket, ItemID: fx.ticketID, Quantity: 1, UnitPriceCents: 1000, RegistrationID: &reg.ID},
			{ItemType: models.PurchaseItemTypeProduct, ItemID: fx.variantID, Quantity: 1, UnitPriceCents: 5000, ProductPurchaseID: &pp.ID},
		} {
			item.PurchaseID = p.ID
			_, err := r.Purchases.CreatePurchaseItem(ctx, item)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed purchase: %v", err)
	}
	return seed
}

// TestReceiveDB_ApproveEndToEnd exercises the full approve path against a
// real Postgres: signed delivery → guarded pending→approved → materialized
// rows flipped (registrations confirmed, product_purchases confirmed,
// participations stay registered) → badge emit + expiry-job cancel +
// notifications.
func TestReceiveDB_ApproveEndToEnd(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	q := sqlc.New(pool)
	runner := database.NewPGXTxRunner(pool)
	r := testrepos.New(q)

	fx := seedDBFixture(t, q)
	seed := seedPendingPurchase(t, r, fx, runner)

	badgeMock, badges := recordBadges(t)
	jobMock, enq := recordJobs(t)
	notifier, notified := recordNotify(t)
	ops := webhooks.New(webhooks.Deps{
		Purchases:        r.Purchases,
		Registrations:    r.Registrations,
		ProductPurchases: r.Products,
		TicketTypes:      r.TicketTypes,
		Products:         r.Products,
		Badges:           badgeMock,
		Notifier:         notifier,
		Jobs:             jobMock,
		Tx:               runner,
		Secret:           testSecret,
	})
	ops.SetCardRaceWait(0)

	err := ops.Receive(context.Background(), input(seed.intentID, "payment.succeeded", []byte(`{"event":"ok"}`)))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}

	ctx := context.Background()

	got, err := r.Purchases.GetByID(ctx, seed.purchaseID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != models.PurchaseStatusApproved {
		t.Fatalf("purchase status = %s, want approved", got.Status)
	}

	reg, err := r.Registrations.GetByID(ctx, seed.regID)
	if err != nil {
		t.Fatalf("registration GetByID: %v", err)
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		t.Fatalf("registration status = %s, want confirmed", reg.Status)
	}

	var ppStatus string
	err = pool.QueryRow(ctx, "SELECT status FROM product_purchases WHERE id = $1", seed.ppID).Scan(&ppStatus)
	if err != nil {
		t.Fatalf("product_purchases read: %v", err)
	}
	if ppStatus != "confirmed" {
		t.Fatalf("product_purchase status = %s, want confirmed", ppStatus)
	}

	emitted := badges.ids()
	if len(emitted) != 1 || emitted[0] != seed.regID {
		t.Fatalf("badge emit = %v, want [%s]", emitted, seed.regID)
	}

	notifies := decoded(notified)
	if len(notifies) != 2 {
		t.Fatalf("notifications = %d, want 2 (stock + purchase)", len(notifies))
	}

	// Account holders never get the gift email — no gifts.send_email job.
	if got := enq.Values(); len(got) != 0 {
		t.Fatalf("jobs enqueued = %v, want none (attendee has an account)", got)
	}
}

// TestReceiveDB_ApproveGiftEmailOnly pins the gifted-ticket email trigger:
// approving a purchase whose ticket attendee has no account yet (email-only
// gift) confirms the registration, defers the badge, and enqueues
// gifts.send_email in the same tx.
func TestReceiveDB_ApproveGiftEmailOnly(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	q := sqlc.New(pool)
	runner := database.NewPGXTxRunner(pool)
	r := testrepos.New(q)

	fx := seedDBFixture(t, q)

	// A pending purchase whose only item is an email-only gift (the
	// split-7 checkout shape for an accountless recipient).
	ctx := context.Background()
	purchaserID := uuid.New()
	intentID := uuid.New()
	var regID uuid.UUID
	err := runner.WithinTx(ctx, func(ctx context.Context) error {
		p, err := r.Purchases.CreatePurchase(ctx, &models.Purchase{
			EditionID:        fx.editionID,
			PurchaserID:      purchaserID,
			Status:           models.PurchaseStatusPending,
			TotalCents:       1000,
			Currency:         "BRL",
			ExpiresAt:        time.Now().Add(10 * time.Minute),
			PayssageIntentID: &intentID,
		})
		if err != nil {
			return err
		}
		reg, err := r.Registrations.Create(ctx, &models.Registration{
			EditionID:      fx.editionID,
			TicketTypeID:   fx.ticketID,
			PurchaserID:    purchaserID,
			AttendeeUserID: nil, // accountless recipient
			AttendeeEmail:  "friend@example.com",
			AttendeeName:   "John Doe",
			Status:         models.RegistrationStatusPending,
		})
		if err != nil {
			return err
		}
		regID = reg.ID
		_, err = r.Purchases.CreatePurchaseItem(ctx, &models.PurchaseItem{
			PurchaseID:     p.ID,
			ItemType:       models.PurchaseItemTypeTicket,
			ItemID:         fx.ticketID,
			Quantity:       1,
			UnitPriceCents: 1000,
			RegistrationID: &reg.ID,
		})
		return err
	})
	if err != nil {
		t.Fatalf("seed gift purchase: %v", err)
	}

	badgeMock, badges := recordBadges(t)
	jobMock, enq := recordJobs(t)
	ops := webhooks.New(webhooks.Deps{
		Purchases:        r.Purchases,
		Registrations:    r.Registrations,
		ProductPurchases: r.Products,
		TicketTypes:      r.TicketTypes,
		Products:         r.Products,
		Badges:           badgeMock,
		Notifier:         mock.Mock[webhooks.Notifier](mock.NewMockController(t)),
		Jobs:             jobMock,
		Tx:               runner,
		Secret:           testSecret,
	})
	ops.SetCardRaceWait(0)

	err = ops.Receive(ctx, input(intentID, "payment.succeeded", []byte(`{"event":"ok"}`)))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}

	reg, err := r.Registrations.GetByID(ctx, regID)
	if err != nil {
		t.Fatalf("registration GetByID: %v", err)
	}
	if reg.Status != models.RegistrationStatusConfirmed {
		t.Fatalf("registration status = %s, want confirmed", reg.Status)
	}
	if reg.AttendeeUserID != nil {
		t.Fatalf("attendee_user_id = %v, want nil (still unclaimed)", *reg.AttendeeUserID)
	}

	// Badge emission is called but deferred by the real badges service for
	// accountless registrations (no profile to attach it to) — that skip is
	// covered by the badges unit test; the emit happens for real when the
	// recipient claims and the my-ticket read re-runs it.
	if emitted := badges.ids(); len(emitted) != 1 || emitted[0] != regID {
		t.Fatalf("badge emit = %v, want [%s] (deferred inside the badges service)", emitted, regID)
	}

	// The gift email job is enqueued inside the confirming tx.
	inserted := enq.Values()
	if len(inserted) != 1 {
		t.Fatalf("jobs enqueued = %d, want 1 (gifts.send_email)", len(inserted))
	}
	args, ok := inserted[0].(jobs.SendGiftEmailArgs)
	if !ok {
		t.Fatalf("inserted args = %T, want jobs.SendGiftEmailArgs", inserted[0])
	}
	if args.RegistrationID != regID {
		t.Fatalf("gift email registration = %s, want %s", args.RegistrationID, regID)
	}
}

// TestReceiveDB_DuplicateDeliveryIsNoOp pins idempotency against real SQL:
// a second delivery finds the purchase already approved, the guarded update
// misses, and no materialized row is touched again.
func TestReceiveDB_DuplicateDeliveryIsNoOp(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	q := sqlc.New(pool)
	runner := database.NewPGXTxRunner(pool)
	r := testrepos.New(q)

	fx := seedDBFixture(t, q)
	seed := seedPendingPurchase(t, r, fx, runner)

	badgeMock, badges := recordBadges(t)
	jobMock, _ := recordJobs(t)
	notifier, notified := recordNotify(t)
	ops := webhooks.New(webhooks.Deps{
		Purchases:        r.Purchases,
		Registrations:    r.Registrations,
		ProductPurchases: r.Products,
		TicketTypes:      r.TicketTypes,
		Products:         r.Products,
		Badges:           badgeMock,
		Notifier:         notifier,
		Jobs:             jobMock,
		Tx:               runner,
		Secret:           testSecret,
	})
	ops.SetCardRaceWait(0)

	ctx := context.Background()
	for i := range 2 {
		err := ops.Receive(ctx, input(seed.intentID, "payment.succeeded", []byte(`{"event":"ok"}`)))
		if err != nil {
			t.Fatalf("Receive #%d: %v", i+1, err)
		}
	}

	got, err := r.Purchases.GetByID(ctx, seed.purchaseID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != models.PurchaseStatusApproved {
		t.Fatalf("purchase status = %s, want approved", got.Status)
	}
	// Badge emitted exactly once (upsert is idempotent on re-delivery).
	if ids := badges.ids(); len(ids) != 1 {
		t.Fatalf("badge emits = %d, want 1", len(ids))
	}
	// The second delivery is a full no-op: no re-notify (the first
	// delivery already published stock + purchase).
	if got := notified.Values(); len(got) != 2 {
		t.Fatalf("notifications = %d, want 2 (first delivery only)", len(got))
	}
}

// TestReceiveDB_RefundEndToEnd drives the full refund path (refund plan
// slice 3): approve via payment.succeeded, then flip via payment.refunded —
// purchase → refunded, materialized rows → cancelled, badge revoked, stock
// NOTIFYed (no purchase event).
func TestReceiveDB_RefundEndToEnd(t *testing.T) {
	pool := testdb.Postgres(t, "../../../db/migrations")
	q := sqlc.New(pool)
	runner := database.NewPGXTxRunner(pool)
	r := testrepos.New(q)

	fx := seedDBFixture(t, q)
	seed := seedPendingPurchase(t, r, fx, runner)

	badgeMock, badges := recordBadges(t)
	jobMock, _ := recordJobs(t)
	notifier, notified := recordNotify(t)
	ops := webhooks.New(webhooks.Deps{
		Purchases:        r.Purchases,
		Registrations:    r.Registrations,
		ProductPurchases: r.Products,
		TicketTypes:      r.TicketTypes,
		Products:         r.Products,
		Badges:           badgeMock,
		Notifier:         notifier,
		Jobs:             jobMock,
		Tx:               runner,
		Secret:           testSecret,
	})
	ops.SetCardRaceWait(0)

	ctx := context.Background()

	err := ops.Receive(ctx, input(seed.intentID, "payment.succeeded", []byte(`{"event":"ok"}`)))
	if err != nil {
		t.Fatalf("approve Receive: %v", err)
	}
	err = ops.Receive(ctx, input(seed.intentID, "payment.refunded", []byte(`{"event":"refund"}`)))
	if err != nil {
		t.Fatalf("refund Receive: %v", err)
	}

	got, err := r.Purchases.GetByID(ctx, seed.purchaseID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != models.PurchaseStatusRefunded {
		t.Fatalf("purchase status = %s, want refunded", got.Status)
	}

	reg, err := r.Registrations.GetByID(ctx, seed.regID)
	if err != nil {
		t.Fatalf("registration GetByID: %v", err)
	}
	if reg.Status != models.RegistrationStatusCancelled {
		t.Fatalf("registration status = %s, want cancelled", reg.Status)
	}

	var ppStatus string
	err = pool.QueryRow(ctx, "SELECT status FROM product_purchases WHERE id = $1", seed.ppID).Scan(&ppStatus)
	if err != nil {
		t.Fatalf("product_purchases read: %v", err)
	}
	if ppStatus != "cancelled" {
		t.Fatalf("product_purchase status = %s, want cancelled", ppStatus)
	}

	// Badge emitted on approve, revoked on refund.
	if ids := badges.ids(); len(ids) != 1 || ids[0] != seed.regID {
		t.Fatalf("badge emits = %v, want [%s]", ids, seed.regID)
	}
	if ids := badges.revokedIDs(); len(ids) != 1 || ids[0] != seed.regID {
		t.Fatalf("badge revokes = %v, want [%s]", ids, seed.regID)
	}

	// Approve published stock + purchase (2); refund publishes stock only (1).
	if got := notified.Values(); len(got) != 3 {
		t.Fatalf("notifications = %d, want 3 (approve stock+purchase, refund stock)", len(got))
	}
	last := notified.Values()[2]
	if !strings.Contains(last, `"kind":"stock"`) {
		t.Fatalf("refund notification = %s, want stock-only (no purchase event)", last)
	}
}
