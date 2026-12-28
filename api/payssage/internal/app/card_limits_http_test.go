package app

import (
	"net/http"
	"strconv"
	"sync"
	"testing"

	"payssage/internal/providers/fakes/mercadopago"
	"payssage/models"
)

// tryCards has n cards refused, for the order each number gives, and answers
// how the last one went.
func (w *world) tryCards(s shop, n int, order func(int) string, buyer object) (last answer) {
	w.t.Helper()
	for i := range n {
		w.mp.Next(mercadopago.HighRisk)
		body := newCard(s.seller, order(i), order(i)+strconv.Itoa(i))
		body["buyer"] = buyer
		last = w.call("POST", "/wallets/"+s.wallet+"/intents", body)
	}
	return last
}

func TestCardTesting(t *testing.T) {
	same := func(int) string { return "order-1" }
	each := strconv.Itoa
	other := object{"email": "other@example.com", "document": "52998224725"}

	t.Run("one buyer, many orders", func(t *testing.T) {
		w := newWorld(t)
		s, neighbour := w.newShop(), w.newShop()
		w.tryCards(s, 5, each, fullBuyer()).is(http.StatusCreated)
		w.tryCards(s, 1, func(int) string { return "6" }, fullBuyer()).problem(http.StatusTooManyRequests, "too-many-cards")

		// Pix still works, so do other buyers, and other wallets.
		w.checkout(s, newPix(s.seller, "pix"))
		w.tryCards(s, 1, func(int) string { return "7" }, other).is(http.StatusCreated)
		w.tryCards(neighbour, 1, each, fullBuyer()).is(http.StatusCreated)

		// A day later it's forgotten, and so are the fingerprints.
		_, err := w.pool.Exec(t.Context(), `UPDATE card_attempts SET created_at = now() - interval '25 hours'`)
		if err != nil {
			t.Fatal(err)
		}
		w.tryCards(s, 1, func(int) string { return "8" }, fullBuyer()).is(http.StatusCreated)
	})
	t.Run("one order, many buyers", func(t *testing.T) {
		w := newWorld(t)
		s := w.newShop()
		for i := range 5 {
			w.tryCards(s, 1, same, object{"email": strconv.Itoa(i) + "@example.com", "document": "0000000000" + strconv.Itoa(i)})
		}
		w.tryCards(s, 1, same, other).problem(http.StatusTooManyRequests, "too-many-cards")
	})
	t.Run("a good card doesn't count", func(t *testing.T) {
		w := newWorld(t)
		s := w.newShop()
		for i := range 7 {
			if got := w.checkout(s, newCard(s.seller, each(i), each(i))).Status; got != models.IntentStatusSucceeded {
				t.Fatalf("payment %d = %s", i, got)
			}
		}
	})
	t.Run("many at once", func(t *testing.T) {
		w := newWorld(t)
		s := w.newShop()
		for range 40 {
			w.mp.Next(mercadopago.HighRisk)
		}
		var wg sync.WaitGroup
		for i := range 40 {
			wg.Go(func() { w.call("POST", "/wallets/"+s.wallet+"/intents", newCard(s.seller, each(i), each(i))) })
		}
		wg.Wait()
		if n := len(w.mp.Requests("POST", "/v1/payments")); n != 5 {
			t.Errorf("%d of 40 cards were tried, want 5", n)
		}
	})
}
