package checkouts_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"sdk/payssage"
	checkouts "univents/internal/features/checkouts"
	"univents/internal/openapi"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// TestGetEditionMyTicket_NoTicketIsNoContent pins the wire contract of "no
// ticket": a 204 with no body, not a panic.
func TestGetEditionMyTicket_NoTicketIsNoContent(t *testing.T) {
	r, ops, _ := newOps(t, nil)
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
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("got %d %q, want 204 with no body", rec.Code, rec.Body.String())
	}
}

// TestMyTicket_UnverifiedAccountClaimsNothing pins that an account that
// never proved it owns its email can't take the gift sent to that address.
func TestMyTicket_UnverifiedAccountClaimsNothing(t *testing.T) {
	r, ops, fs := newOps(t, func(_ uuid.UUID, _ payssage.CreateIntentRequest) (*payssage.Intent, error) {
		return pixIntent(), nil
	})
	fx := seedStore(t, r)
	buyerID, attackerID := uuid.New(), uuid.New()
	fs.actors.seed("buyer@example.com", buyerID)

	checkoutConfirmedGift(t, r, ops, fx.editionID, fx.ticketID, buyerID,
		&checkouts.Attendee{Email: "victim@example.com", Name: "Victim"})
	fs.actors.seedUnverified("victim@example.com", attackerID)

	ticket, err := ops.MyTicket(context.Background(), fx.editionID, attackerID)
	if err != nil {
		t.Fatalf("MyTicket: %v", err)
	}
	if ticket != nil {
		t.Fatalf("ticket = %+v, want nil (email not verified)", ticket)
	}
}
