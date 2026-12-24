package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/email"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/jobs"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/internal/testseed"
	"univents/models"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// newSender mocks the SMTP seam: every send returns err, and the captor
// holds every message sent.
func newSender(t *testing.T, err error) (jobs.EmailSender, matchers.ArgumentCaptor[email.Message]) {
	t.Helper()
	sender := mock.Mock[jobs.EmailSender](mock.NewMockController(t))
	sent := mock.Captor[email.Message]()
	_ = mock.When(sender.Send(mock.AnyContext(), sent.Capture())).ThenReturn(err)
	_ = mock.When(sender.SendWithInlineImage(mock.AnyContext(), sent.Capture(), mock.Any[email.InlineImage]())).ThenReturn(err)
	return sender, sent
}

// ── purchases.expire ─────────────────────────────────────────────────────

func expire(t *testing.T, w *testseed.World, purchaseID uuid.UUID) {
	t.Helper()
	err := w.Work(nil, jobs.ExpirePurchaseArgs{PurchaseID: purchaseID})
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
}

// TestExpire_PendingExpires pins the expiry path: purchase → expired,
// materialized rows flipped (registrations/product_purchases → expired),
// stock freed, notifications fired.
func TestExpire_PendingExpires(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)

	expire(t, w, order.Purchase.ID)

	for table, id := range map[string]uuid.UUID{
		"purchases": order.Purchase.ID, "registrations": order.Registration.ID, "product_purchases": order.Product.ID,
	} {
		if got := w.StatusOf(table, id); got != "expired" {
			t.Fatalf("%s = %s, want expired", table, got)
		}
	}

	// Stock freed: availability returns to its base (expired purchases don't
	// count as reserved).
	avail, err := purchasing.Availability(context.Background(), w.DB, order.Purchase.EditionID)
	if err != nil {
		t.Fatalf("availability: %v", err)
	}
	for _, a := range avail {
		if a.ReservedQuantity != 0 {
			t.Fatalf("%s reserved = %d, want 0 (stock freed)", a.ItemType, a.ReservedQuantity)
		}
	}
	if got := w.Published(); len(got) != 2 || !strings.Contains(got[1], `"status":"expired"`) {
		t.Fatalf("notifications = %v, want stock + purchase.expired", got)
	}
}

// TestExpire_ApprovedIsNoOp pins the backstop contract: a purchase already
// approved (webhook won the race; the job cancel missed) is left alone.
func TestExpire_ApprovedIsNoOp(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusApproved)

	expire(t, w, order.Purchase.ID)
	wantApproved(t, w, order)
}

// TestExpire_ApprovedMeanwhileIsNoOp pins the guard in the update itself: the
// webhook approves the purchase after the job read it pending.
func TestExpire_ApprovedMeanwhileIsNoOp(t *testing.T) {
	first := testseed.New(t)
	order := first.Order(first.Store(), models.PurchaseStatusPending)
	approved := false
	w := first.Hook(func(sql string) error {
		if !approved && testseed.IsQuery(sql, "UpdatePurchaseStatusIf") {
			approved = true
			first.Exec("UPDATE purchases SET status = 'approved' WHERE id = $1", order.Purchase.ID)
			first.Exec("UPDATE registrations SET status = 'confirmed' WHERE id = $1", order.Registration.ID)
		}
		return nil
	})

	expire(t, w, order.Purchase.ID)
	wantApproved(t, w, order)
}

func wantApproved(t *testing.T, w *testseed.World, order testseed.Order) {
	t.Helper()
	if got := w.StatusOf("purchases", order.Purchase.ID); got != "approved" {
		t.Fatalf("purchase = %s, want approved (untouched)", got)
	}
	if got := w.StatusOf("registrations", order.Registration.ID); got != "confirmed" {
		t.Fatalf("registration = %s, want confirmed (untouched)", got)
	}
	if got := w.Published(); len(got) != 0 {
		t.Fatalf("notifications = %v, want none for a no-op", got)
	}
}

// TestExpire_DoubleRunIsIdempotent pins double-run safety: the second run
// finds the purchase already expired and does nothing.
func TestExpire_DoubleRunIsIdempotent(t *testing.T) {
	w := testseed.New(t)
	order := w.Order(w.Store(), models.PurchaseStatusPending)

	expire(t, w, order.Purchase.ID)
	expire(t, w, order.Purchase.ID)

	if got := w.StatusOf("purchases", order.Purchase.ID); got != "expired" {
		t.Fatalf("status = %s, want expired", got)
	}
	if got := w.Published(); len(got) != 2 {
		t.Fatalf("notifications = %v, want the first run's only", got)
	}
}

// TestExpire_MissingPurchaseIsNoOp pins the rollback contract: the expiry
// job is enqueued inside the checkout tx, before commit, so a rolled-back
// checkout leaves a job for a purchase that never existed — a no-op, not a
// retry.
func TestExpire_MissingPurchaseIsNoOp(t *testing.T) {
	w := testseed.New(t)
	expire(t, w, uuid.New())
	if got := w.Published(); len(got) != 0 {
		t.Fatalf("notifications = %v, want none", got)
	}
}

// ── gifts.send_email ─────────────────────────────────────────────────────

// seedGift gives a confirmed ticket to an address without an account.
func seedGift(w *testseed.World) (*models.Event, *models.Registration) {
	event := w.Event(func(in *sqlc.CreateEventParams) { in.FullName = "Gift Email Test Event" })
	return event, w.Gift(w.Ticket(w.Edition(event), 1000, new(10)), "friend@example.com", models.RegistrationStatusConfirmed)
}

// TestSendGiftEmail_SendsToAccountlessRecipient pins the gifted-ticket
// email: a confirmed email-only registration gets the claim instructions at
// the recipient's address, naming the event/edition and linking the event
// page (whose my-ticket read performs the lazy claim).
func TestSendGiftEmail_SendsToAccountlessRecipient(t *testing.T) {
	w := testseed.New(t)
	event, reg := seedGift(w)
	sender, sent := newSender(t, nil)

	err := w.Work(sender, jobs.SendGiftEmailArgs{RegistrationID: reg.ID})
	if err != nil {
		t.Fatalf("Work: %v", err)
	}

	msgs := sent.Values()
	if len(msgs) != 1 {
		t.Fatalf("sends = %d, want 1", len(msgs))
	}
	msg := msgs[0]
	if len(msg.To) != 1 || msg.To[0] != "friend@example.com" {
		t.Fatalf("to = %v, want [friend@example.com]", msg.To)
	}
	if !strings.Contains(msg.Subject, event.FullName) {
		t.Fatalf("subject = %q, want the event name", msg.Subject)
	}
	for _, want := range []string{"Attendee", "Standard", "Test Edition", "/events/" + event.Slug} {
		if !strings.Contains(msg.Body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if !msg.HTML {
		t.Fatal("message must be HTML")
	}
}

// TestSendGiftEmail_Skips pins what is not announced: a gift the recipient
// claimed (the badge email covers the confirmation), and one nobody paid for
// (an abandoned reservation must not email the recipient).
func TestSendGiftEmail_Skips(t *testing.T) {
	for name, change := range map[string]string{
		"claimed":     "UPDATE registrations SET attendee_user_id = gen_random_uuid()",
		"unconfirmed": "UPDATE registrations SET status = 'pending'",
	} {
		t.Run(name, func(t *testing.T) {
			w := testseed.New(t)
			_, reg := seedGift(w)
			w.Exec(change)
			sender, sent := newSender(t, nil)

			err := w.Work(sender, jobs.SendGiftEmailArgs{RegistrationID: reg.ID})
			if err != nil {
				t.Fatalf("Work: %v", err)
			}
			if n := len(sent.Values()); n != 0 {
				t.Fatalf("sends = %d, want 0", n)
			}
		})
	}
}

// TestSendGiftEmail_RetriesOnSendFailure pins the retry contract: a send
// failure is returned so the job carrier retries with backoff.
func TestSendGiftEmail_RetriesOnSendFailure(t *testing.T) {
	w := testseed.New(t)
	_, reg := seedGift(w)
	sender, _ := newSender(t, errors.New("smtp down"))

	err := w.Work(sender, jobs.SendGiftEmailArgs{RegistrationID: reg.ID})
	if err == nil {
		t.Fatal("Work: err = nil, want the send error (the job is retried)")
	}
}

// TestSendGiftEmail_DeliversViaSMTP proves the email actually arrives: the
// job runs against a real SMTP server (the same mailpit image the dev
// compose stack uses, in testcontainers) and the message is verified
// through mailpit's HTTP API. Skipped when no Docker daemon is reachable,
// like the rest of the integration suite.
func TestSendGiftEmail_DeliversViaSMTP(t *testing.T) {
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	mailpit, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		Image:        "axllent/mailpit:v1.30.7",
		ExposedPorts: []string{"1025/tcp", "8025/tcp"},
		WaitingFor:   wait.ForHTTP("/api/v1/messages").WithPort("8025/tcp").WithStartupTimeout(60 * time.Second),
		Started:      true,
	})
	if err != nil {
		t.Fatalf("start mailpit: %v", err)
	}
	t.Cleanup(func() { _ = mailpit.Terminate(ctx) })

	host, err := mailpit.Host(ctx)
	if err != nil {
		t.Fatalf("mailpit host: %v", err)
	}
	smtpPort, err := mailpit.MappedPort(ctx, "1025/tcp")
	if err != nil {
		t.Fatalf("mailpit smtp port: %v", err)
	}
	apiPort, err := mailpit.MappedPort(ctx, "8025/tcp")
	if err != nil {
		t.Fatalf("mailpit api port: %v", err)
	}

	w := testseed.New(t)
	event, reg := seedGift(w)

	// The real SMTP client, pointed at the mailpit container (same code
	// path the deployed worker uses: lib/email → SMTP).
	smtpPortNum, err := strconv.Atoi(smtpPort.Port())
	if err != nil {
		t.Fatalf("smtp port %q: %v", smtpPort.Port(), err)
	}
	sender := email.NewClient(email.Config{Host: host, Port: smtpPortNum, From: "univents@test", TLS: false})

	err = w.Work(sender, jobs.SendGiftEmailArgs{RegistrationID: reg.ID})
	if err != nil {
		t.Fatalf("Work: %v", err)
	}

	// Ask mailpit what it received — this is the delivery proof.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+net.JoinHostPort(host, apiPort.Port())+"/api/v1/messages", nil)
	if err != nil {
		t.Fatalf("mailpit request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("mailpit api: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read mailpit response: %v", err)
	}
	var inbox struct {
		Total    int `json:"total"`
		Messages []struct {
			Subject string `json:"Subject"`
			To      []struct {
				Address string `json:"Address"`
			} `json:"To"`
		} `json:"messages"`
	}
	err = json.Unmarshal(body, &inbox)
	if err != nil {
		t.Fatalf("decode mailpit response %q: %v", body, err)
	}

	if inbox.Total != 1 || len(inbox.Messages) != 1 {
		t.Fatalf("mailpit messages = %d (%d listed), want exactly 1 delivered", inbox.Total, len(inbox.Messages))
	}
	msg := inbox.Messages[0]
	if len(msg.To) != 1 || msg.To[0].Address != "friend@example.com" {
		t.Fatalf("delivered to = %+v, want [friend@example.com]", msg.To)
	}
	if !strings.Contains(msg.Subject, event.FullName) {
		t.Fatalf("delivered subject = %q, want the event name", msg.Subject)
	}
}

// ── badges.send_email ────────────────────────────────────────────────────

// seedBadge gives a badge to the holder of a confirmed ticket.
func seedBadge(t *testing.T, w *testseed.World) jobs.SendBadgeEmailArgs {
	t.Helper()
	reg := w.Registration(w.Ticket(w.Edition(w.Event()), 1000, nil), uuid.New(), models.RegistrationStatusConfirmed)
	emission, err := w.Badges.EmitForConfirmedRegistration(context.Background(), reg.ID)
	if err != nil {
		t.Fatalf("emit badge: %v", err)
	}
	return jobs.SendBadgeEmailArgs{EmissionID: emission.ID, RegistrationID: reg.ID}
}

func badgeEmailed(w *testseed.World) bool {
	return testseed.Read[bool](w, "SELECT email_sent_at IS NOT NULL FROM badge_emissions")
}

func TestSendBadgeEmail_SendsAndMarks(t *testing.T) {
	w := testseed.New(t)
	args := seedBadge(t, w)
	sender, sent := newSender(t, nil)

	// The second run is a retry: the email goes out once.
	for range 2 {
		err := w.Work(sender, args)
		if err != nil {
			t.Fatalf("Work: %v", err)
		}
	}
	to := testseed.Read[string](w, "SELECT attendee_email FROM registrations")
	if got := sent.Values(); len(got) != 1 || got[0].To[0] != to {
		t.Fatalf("want one email to the attendee, got %+v", got)
	}
	if !badgeEmailed(w) {
		t.Fatal("the emission isn't marked as emailed")
	}
}

func TestSendBadgeEmail_Skips(t *testing.T) {
	for name, change := range map[string]string{
		"unconfirmed": "UPDATE registrations SET status = 'pending'",
		"revoked":     "UPDATE badge_emissions SET status = 'revoked'",
		"rolled back": "DELETE FROM badge_emissions",
	} {
		t.Run(name, func(t *testing.T) {
			w := testseed.New(t)
			args := seedBadge(t, w)
			w.Exec(change)
			sender, sent := newSender(t, nil)

			err := w.Work(sender, args)
			if err != nil {
				t.Fatalf("Work: %v", err)
			}
			if got := sent.Values(); len(got) != 0 {
				t.Fatalf("want no email, got %+v", got)
			}
		})
	}
}

func TestSendBadgeEmail_SendErrorIsRetried(t *testing.T) {
	w := testseed.New(t)
	args := seedBadge(t, w)
	sender, _ := newSender(t, errors.New("smtp down"))

	err := w.Work(sender, args)
	if err == nil {
		t.Fatal("want the send error returned so the carrier retries")
	}
	if badgeEmailed(w) {
		t.Fatal("the emission is marked as emailed, and the send failed")
	}
}
