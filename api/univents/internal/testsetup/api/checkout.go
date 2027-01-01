package api

import (
	"net/http"
	"time"
	"uuid"

	"univents/models"
)

// ForTicket is a line of a cart: a ticket for whoever has an address.
func ForTicket(ticket *models.TicketType, email string) Object {
	return Object{"item_type": "ticket", "item_id": ticket.ID, "quantity": 1, "attendee": Object{"email": email, "name": "Attendee"}}
}

// ForProduct is a line of a cart with some of a product.
func ForProduct(variant *models.ProductVariant, quantity int) Object {
	return Object{"item_type": "product", "item_id": variant.ID, "quantity": quantity}
}

// Checkout sends somebody's cart, to pay by pix.
func (f *API) Checkout(who *Person, edition *models.Edition, lines ...Object) Answer {
	f.T.Helper()
	return who.Call(http.MethodPost, Path("editions", edition.ID, "/checkout"), Object{
		"payment_method": "pix", "items": lines,
		"payer": Object{"email": who.Email, "identification_type": "CPF", "identification_number": "12345678909"},
	})
}

// Buy is a Checkout that works.
func (f *API) Buy(who *Person, edition *models.Edition, lines ...Object) models.CheckoutResultView {
	f.T.Helper()
	return f.Checkout(who, edition, lines...).Read[models.CheckoutResultView](http.StatusCreated)
}

// Paid says that a purchase was paid. It writes the rows, so nothing else
// happens, like the badge.
func (f *API) Paid(purchase uuid.UUID) {
	f.T.Helper()
	f.Exec(`UPDATE purchases SET status = 'approved' WHERE id = $1`, purchase)
	f.Exec(`UPDATE registrations SET status = 'confirmed' WHERE id IN (SELECT registration_id FROM purchase_items WHERE purchase_id = $1)`, purchase)
	f.Exec(`UPDATE product_purchases SET status = 'confirmed' WHERE id IN (SELECT product_purchase_id FROM purchase_items WHERE purchase_id = $1)`, purchase)
}

// Exec runs SQL, for what no request can do.
func (f *API) Exec(sql string, args ...any) {
	f.T.Helper()
	f.Database.Exec(f.T, sql, args...)
}

// Meanwhile runs something that has to wait for a change somebody else is
// making: the change is there, but only commits once it waits.
func (f *API) Meanwhile(change string, run func()) {
	f.T.Helper()
	tx, err := f.Database.Pool.Begin(f.T.Context())
	if err != nil {
		f.T.Fatal(err)
	}
	defer func() { _ = tx.Rollback(f.T.Context()) }()
	_, err = tx.Exec(f.T.Context(), change)
	if err != nil {
		f.T.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		run()
	}()
	for deadline := time.Now().Add(5 * time.Second); f.Database.Count(f.T, `pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			f.T.Fatalf("nothing waits for %s", change)
		}
	}
	err = tx.Commit(f.T.Context())
	if err != nil {
		f.T.Fatal(err)
	}
	<-done
}
