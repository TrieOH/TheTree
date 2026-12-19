package checkouts_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sdk/payssage"
	"univents/internal/authz"
	checkouts "univents/internal/features/checkouts"
	checkoutjobs "univents/internal/features/checkouts/jobs"
	"univents/internal/sqlc"
	"univents/internal/testrepos"
	"univents/models"
)

type checkoutQueryCounter struct {
	count atomic.Int64
}

func (q *checkoutQueryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	q.count.Add(1)
	return ctx
}

func (q *checkoutQueryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestMeasureCheckoutAndExpireBatchPerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	basePool := testdb.Postgres(t, "../../../db/migrations")
	counter := &checkoutQueryCounter{}
	cfg := basePool.Config().Copy()
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("pgxpool.NewWithConfig: %v", err)
	}
	defer pool.Close()

	ctx := context.Background()
	q := sqlc.New(pool)
	tx := database.NewPGXTxRunner(pool)
	r := testrepos.New(q)

	ps := newFakePayssage(func(_ uuid.UUID, _ payssage.CreateIntentRequest) (*payssage.Intent, error) {
		return pixIntent(), nil
	})
	fs := &fakes{
		badges:   &fakeBadges{},
		notifier: &fakeNotifier{},
		jobs:     &fakeJobs{},
		tokens:   &fakeTokens{},
		payssage: ps,
		actors:   newFakeActors(),
	}
	ops := checkouts.New(checkouts.Deps{
		Purchases:        r.Purchases,
		Editions:         r.Editions,
		Events:           r.Events,
		TicketTypes:      r.TicketTypes,
		Products:         r.Products,
		Registrations:    r.Registrations,
		ProductPurchases: r.Products,
		Badges:           fs.badges,
		Notifier:         fs.notifier,
		Jobs:             fs.jobs,
		Tx:               tx,
		Payssage:         ps,
		WalletID:         walletID,
		Tokens:           fs.tokens,
		Actors:           fs.actors,
		Authz:            authz.New(r.Events),
	})
	expireWorker := checkoutjobs.NewExpirePurchaseWorker(
		r.Purchases, r.Registrations, r.Products, fs.notifier, tx,
	)

	// Seed 1 edition with 5 ticket types + 5 product variants (10-item cart).
	fx := seedStore(t, r)
	ticketIDs := make([]uuid.UUID, 5)
	variantIDs := make([]uuid.UUID, 5)
	for i := range 5 {
		maxQ := 1000
		tt, err := r.TicketTypes.Create(ctx, &models.TicketType{
			EditionID:   fx.editionID,
			Name:        fmt.Sprintf("Batch Ticket %d", i),
			PriceCents:  2000,
			MaxQuantity: &maxQ,
		})
		if err != nil {
			t.Fatalf("create ticket type %d: %v", i, err)
		}
		ticketIDs[i] = tt.ID

		prod, err := r.Products.CreateProduct(ctx, &models.Product{
			EditionID:  fx.editionID,
			VendorCode: fmt.Sprintf("BP-%d", i),
		})
		if err != nil {
			t.Fatalf("create product %d: %v", i, err)
		}
		stock := 1000
		v, err := r.Products.CreateVariant(ctx, &models.ProductVariant{
			EditionID:  fx.editionID,
			ProductID:  prod.ID,
			VendorCode: fmt.Sprintf("BV-%d", i),
			Name:       fmt.Sprintf("Batch Variant %d", i),
			Price:      1500,
			Stock:      &stock,
		})
		if err != nil {
			t.Fatalf("create variant %d: %v", i, err)
		}
		variantIDs[i] = v.ID
	}

	const runs = 40
	checkoutDurs := make([]time.Duration, runs)
	expireDurs := make([]time.Duration, runs)
	var checkoutQueries, expireQueries int64

	for run := range runs {
		purchaserID := uuid.New()
		buyerEmail := fmt.Sprintf("buyer-%d@example.com", run)
		fs.actors.seed(buyerEmail, purchaserID)

		var lines []checkouts.CheckoutLine
		// 1 self ticket + 4 gift tickets + 5 product variants = 10 items
		lines = append(lines, ticketLine(ticketIDs[0], &checkouts.Attendee{
			UserID: &purchaserID,
			Email:  buyerEmail,
			Name:   "Buyer",
		}))
		for g := 1; g < 5; g++ {
			lines = append(lines, ticketLine(ticketIDs[g], &checkouts.Attendee{
				Email: fmt.Sprintf("gift-%d-%d@example.com", run, g),
				Name:  fmt.Sprintf("Gift %d", g),
			}))
		}
		for p := range 5 {
			lines = append(lines, productLine(variantIDs[p], 1))
		}

		counter.count.Store(0)
		t0 := time.Now()
		res, err := ops.Checkout(ctx, fx.editionID, purchaserID, pixInput(lines...))
		if err != nil {
			t.Fatalf("Checkout run %d: %v", run, err)
		}
		checkoutDurs[run] = time.Since(t0)
		checkoutQueries += counter.count.Load()

		counter.count.Store(0)
		t1 := time.Now()
		err = expireWorker.Work(ctx, checkoutjobs.ExpirePurchaseArgs{PurchaseID: res.PurchaseID})
		if err != nil {
			t.Fatalf("Expire run %d: %v", run, err)
		}
		expireDurs[run] = time.Since(t1)
		expireQueries += counter.count.Load()
	}

	report := func(name string, durs []time.Duration, totalQ, maxPerCall int64) {
		slices.Sort(durs)
		var sum time.Duration
		for _, d := range durs {
			sum += d
		}
		perCall := float64(totalQ) / float64(runs)
		fmt.Printf("UNIVENTS_BATCH %s | n=%d (10-item cart) | queries/call=%.2f | avg=%v | p50=%v | p95=%v\n",
			name, runs, perCall, sum/time.Duration(runs), durs[runs/2], durs[runs*95/100])
		if totalQ > maxPerCall*runs {
			t.Fatalf("%s used %.2f queries/call, want <= %d (batching regression)", name, perCall, maxPerCall)
		}
	}
	report("checkout_10_items", checkoutDurs, checkoutQueries, 20)
	report("expire_10_items", expireDurs, expireQueries, 8)
}
