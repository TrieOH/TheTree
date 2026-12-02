package checkouts_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	idx "sdk/identityx"
	"sdk/payssage"
	checkouts "univents/internal/features/checkouts"
	"univents/internal/openapi"
)

// TestGetEditionMyTicket_NoTicketIsNullBody pins the wire contract of "no
// ticket": a 200 whose body is null, not a panic.
func TestGetEditionMyTicket_NoTicketIsNullBody(t *testing.T) {
	r, ops, _, _ := newOps(t, nil)
	fx := seedStore(t, r)

	ctx := idx.WithIdentity(context.Background(), &idx.Identity{Sub: idx.Subject{ID: uuid.New()}})
	res, err := checkouts.NewHandlers(ops).GetEditionMyTicket(ctx, openapi.GetEditionMyTicketRequestObject{EditionId: fx.editionID})
	if err != nil {
		t.Fatalf("GetEditionMyTicket: %v", err)
	}

	rec := httptest.NewRecorder()
	err = res.VisitGetEditionMyTicketResponse(rec)
	if err != nil {
		t.Fatalf("write response: %v", err)
	}
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("got %d %q, want 200 null", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type = %q, want application/json", ct)
	}
}

// TestMyTicket_UnverifiedAccountClaimsNothing pins that an account that
// never proved it owns its email can't take the gift sent to that address.
func TestMyTicket_UnverifiedAccountClaimsNothing(t *testing.T) {
	r, ops, fs, _ := newOps(t, func(_ uuid.UUID, _ payssage.CreateIntentRequest) (*payssage.Intent, error) {
		return pixIntent(), nil
	})
	fx := seedStore(t, r)
	buyerID, attackerID := uuid.New(), uuid.New()
	fs.actors.seed("buyer@example.com", buyerID)

	freeTicket := seedFreeTicket(t, r.TicketTypes, fx.editionID)
	_, err := ops.Checkout(context.Background(), fx.editionID, buyerID, pixInput(
		ticketLine(freeTicket.ID, &checkouts.Attendee{Email: "victim@example.com", Name: "Victim"}),
	))
	if err != nil {
		t.Fatalf("gift checkout: %v", err)
	}
	fs.actors.seedUnverified("victim@example.com", attackerID)

	ticket, err := ops.MyTicket(context.Background(), fx.editionID, attackerID)
	if err != nil {
		t.Fatalf("MyTicket: %v", err)
	}
	if ticket != nil {
		t.Fatalf("ticket = %+v, want nil (email not verified)", ticket)
	}
}
