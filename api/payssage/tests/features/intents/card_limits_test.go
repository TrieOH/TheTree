package intents_test

import (
	"net/http"
	"strconv"
	"sync"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/internal/testsetup/api"
	"payssage/models"
)

func TestCardTesting(t *testing.T) {
	same := func(int) string { return "order-1" }
	each := strconv.Itoa
	other := api.Object{"email": "other@example.com", "document": "52998224725"}

	t.Run("one buyer, many orders", func(t *testing.T) {
		w := api.New(t)
		s, neighbour := w.NewShop(), w.NewShop()
		w.TryCards(s, 5, each, api.FullBuyer()).Is(http.StatusCreated)
		w.TryCards(s, 1, func(int) string { return "6" }, api.FullBuyer()).Problem(http.StatusTooManyRequests, "too-many-cards")

		// Pix still works, so do other buyers, and other wallets.
		w.Checkout(s, api.NewPix(s.Seller, "pix"))
		w.TryCards(s, 1, func(int) string { return "7" }, other).Is(http.StatusCreated)
		w.TryCards(neighbour, 1, each, api.FullBuyer()).Is(http.StatusCreated)

		// A day later it's forgotten, and so are the fingerprints.
		_, err := w.DB.Pool.Exec(t.Context(), `UPDATE card_attempts SET created_at = now() - interval '25 hours'`)
		if err != nil {
			t.Fatal(err)
		}
		w.TryCards(s, 1, func(int) string { return "8" }, api.FullBuyer()).Is(http.StatusCreated)
	})
	t.Run("one order, many buyers", func(t *testing.T) {
		w := api.New(t)
		s := w.NewShop()
		for i := range 5 {
			w.TryCards(s, 1, same, api.Object{"email": strconv.Itoa(i) + "@example.com", "document": "0000000000" + strconv.Itoa(i)})
		}
		w.TryCards(s, 1, same, other).Problem(http.StatusTooManyRequests, "too-many-cards")
	})
	t.Run("a good card doesn't count", func(t *testing.T) {
		w := api.New(t)
		s := w.NewShop()
		for i := range 7 {
			if got := w.Checkout(s, api.NewCard(s.Seller, each(i), each(i))).Status; got != models.IntentStatusSucceeded {
				t.Fatalf("payment %d = %s", i, got)
			}
		}
	})
	t.Run("many at once", func(t *testing.T) {
		w := api.New(t)
		s := w.NewShop()
		for range 40 {
			w.MP.Next(mercadopago.HighRisk)
		}
		var wg sync.WaitGroup
		for i := range 40 {
			wg.Go(func() { w.Call("POST", "/wallets/"+s.Wallet+"/intents", api.NewCard(s.Seller, each(i), each(i))) })
		}
		wg.Wait()
		if n := len(w.MP.Requests("POST", "/v1/payments")); n != 5 {
			t.Errorf("%d of 40 cards were tried, want 5", n)
		}
	})
}
