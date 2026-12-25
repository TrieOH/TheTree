package checkouts_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"univents/internal/jobs"
	"univents/internal/testseed"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/values"
)

func TestMeasureCheckoutAndExpireBatchPerf(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real DB perf measurement in -short mode")
	}

	var count atomic.Int64
	ops, fs := opsOn(t, testseed.New(t).Hook(func(string) error {
		count.Add(1)
		return nil
	}), pixFn)

	// Seed 1 edition with 5 ticket types + 5 product variants (10-item cart).
	ctx := context.Background()
	fx := fs.Store()
	ticketIDs := make([]uuid.UUID, 5)
	variantIDs := make([]uuid.UUID, 5)
	for i := range 5 {
		ticketIDs[i] = fs.Ticket(fx.Edition, 2000, new(1000)).ID
		variantIDs[i] = fs.Variant(fx.Edition, 1500, new(1000)).ID
	}

	const runs = 40
	checkoutDurs := make([]time.Duration, runs)
	expireDurs := make([]time.Duration, runs)
	var checkoutQueries, expireQueries int64

	for run := range runs {
		purchaserID := uuid.New()
		buyerEmail := fmt.Sprintf("buyer-%d@example.com", run)
		fs.Account(buyerEmail, purchaserID)

		lines := make([]models.CheckoutItem, 0, 10)
		// 1 self ticket + 4 gift tickets + 5 product variants = 10 items
		lines = append(lines, ticketLine(ticketIDs[0], &models.CheckoutAttendee{
			UserID: &purchaserID,
			Email:  values.Email(buyerEmail),
			Name:   "Buyer",
		}))
		for g := 1; g < 5; g++ {
			lines = append(lines, ticketLine(ticketIDs[g], &models.CheckoutAttendee{
				Email: values.Email(fmt.Sprintf("gift-%d-%d@example.com", run, g)),
				Name:  fmt.Sprintf("Gift %d", g),
			}))
		}
		for p := range 5 {
			lines = append(lines, productLine(variantIDs[p], 1))
		}

		count.Store(0)
		t0 := time.Now()
		res, err := ops.CreateEditionCheckout(ctx, testseed.Person(purchaserID), fx.Edition.ID, pixInput(lines...))
		if err != nil {
			t.Fatalf("Checkout run %d: %v", run, err)
		}
		checkoutDurs[run] = time.Since(t0)
		checkoutQueries += count.Load()

		count.Store(0)
		t1 := time.Now()
		err = fs.Work(nil, jobs.ExpirePurchaseArgs{PurchaseID: res.PurchaseID})
		if err != nil {
			t.Fatalf("Expire run %d: %v", run, err)
		}
		expireDurs[run] = time.Since(t1)
		expireQueries += count.Load()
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
