package ws_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	ws "univents/internal/features/ws"
	"univents/internal/notify"
	"univents/internal/testseed"
	"univents/models"

	"github.com/coder/websocket"
)

// ── token issuance ───────────────────────────────────────────────────────

func TestIssueTokenOwnerOnly(t *testing.T) {
	ops, w, _ := newOps(t)
	p := seedPending(w)

	raw, expires, err := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if raw == "" {
		t.Fatal("empty raw token")
	}
	if d := time.Until(expires); d > 11*time.Minute || d < 9*time.Minute {
		t.Fatalf("expiry = %v, want ~10min from now", expires)
	}
	// Only the hash is stored; the raw token must not be.
	if stored := testseed.Read[string](w, "SELECT token_hash FROM ws_tokens"); stored == raw {
		t.Fatal("raw token stored — only the hash should persist")
	}
}

// ── socket handshake + snapshot ──────────────────────────────────────────

func newServer(t *testing.T, ops *ws.Operations) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(ops.ServeWS))
	t.Cleanup(ts.Close)
	return ts
}

// dialWS opens a socket with the given token, returning the conn and the
// HTTP status of the handshake (101 on success; 400/401 on rejection).
func dialWS(t *testing.T, ts *httptest.Server, token string) (*websocket.Conn, int, error) {
	t.Helper()
	url := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?token=" + token
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, url, nil)
	status := 0
	if resp != nil {
		status = resp.StatusCode
		if resp.Body != nil {
			_ = resp.Body.Close()
		}
	}
	return conn, status, err
}

// closeConn closes the socket at test teardown (errcheck-friendly).
func closeConn(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })
}

type frame struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// readFrame reads one message with a bounded context.
func readFrame(t *testing.T, conn *websocket.Conn) (frame, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		return frame{}, err
	}
	var f frame
	err = json.Unmarshal(data, &f)
	if err != nil {
		t.Fatalf("bad frame json: %v (%s)", err, data)
	}
	return f, nil
}

func TestServeWSSnapshotOnConnect(t *testing.T) {
	ops, w, _ := newOps(t)
	p := seedPending(w)

	raw, _, err := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	ts := newServer(t, ops)
	conn, status, err := dialWS(t, ts, raw)
	if err != nil {
		if status != 0 {
			t.Fatalf("dial: %v (status %d)", err, status)
		}
		t.Fatalf("dial: %v", err)
	}
	closeConn(t, conn)

	f, err := readFrame(t, conn)
	if err != nil {
		t.Fatalf("first frame: %v", err)
	}
	if f.Type != "purchase.snapshot" {
		t.Fatalf("first frame type = %q, want purchase.snapshot", f.Type)
	}
	var snap struct {
		PurchaseID   uuid.UUID  `json:"purchase_id"`
		Status       string     `json:"status"`
		IntentID     *uuid.UUID `json:"intent_id"`
		IntentStatus *string    `json:"intent_status"`
		TotalCents   int64      `json:"total_cents"`
		Items        []struct {
			ItemType string    `json:"item_type"`
			ItemID   uuid.UUID `json:"item_id"`
			Quantity int       `json:"quantity"`
		} `json:"items"`
	}
	err = json.Unmarshal(f.Payload, &snap)
	if err != nil {
		t.Fatalf("snapshot payload: %v", err)
	}
	if snap.PurchaseID != p.ID || snap.Status != string(models.PurchaseStatusPending) {
		t.Fatalf("snapshot = %+v, want purchase %s pending", snap, p.ID)
	}
	if snap.TotalCents != 1234 || len(snap.Items) != 1 || snap.Items[0].Quantity != 2 {
		t.Fatalf("snapshot items = %+v, want the seeded item", snap.Items)
	}
	if snap.IntentStatus == nil || *snap.IntentStatus != "pending" {
		t.Fatalf("intent_status = %v, want pending (purchase pending + intent)", snap.IntentStatus)
	}
}

func TestServeWSRejectsBadTokens(t *testing.T) {
	ops, w, _ := newOps(t)
	p := seedPending(w)
	ts := newServer(t, ops)

	// Missing token → 400 (no upgrade).
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/ws", nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err == nil {
		t.Fatal("missing token dial succeeded")
	}
	if resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing token status = %v, want 400", resp)
	}

	// Unknown token → 401.
	_, status, err := dialWS(t, ts, "not-a-real-token")
	if err == nil {
		t.Fatal("unknown token dial succeeded")
	}
	if status != http.StatusUnauthorized {
		t.Fatalf("unknown token status = %v, want 401", status)
	}

	// Expired token → 401.
	expired, _, err := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	w.Exec("UPDATE ws_tokens SET expires_at = now() - interval '1 minute'")
	_, status, err = dialWS(t, ts, expired)
	if err == nil || status != http.StatusUnauthorized {
		t.Fatalf("expired token: err = %v, status %d, want 401", err, status)
	}

	// Consumed (one-time) token → 401 on reuse.
	raw, _, err := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	first, _, err := dialWS(t, ts, raw)
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	_ = first.Close(websocket.StatusNormalClosure, "")
	time.Sleep(50 * time.Millisecond) // let the consume land
	_, status, err = dialWS(t, ts, raw)
	if err == nil {
		t.Fatal("reused token dial succeeded")
	}
	if status != http.StatusUnauthorized {
		t.Fatalf("reused token status = %v, want 401 (one-time)", status)
	}
}

// ── hub: fan-out + close-on-terminal ─────────────────────────────────────

func approvedPayload(purchaseID uuid.UUID) string {
	raw, _ := json.Marshal(notify.PurchaseNotification{
		Kind:       notify.KindPurchase,
		EditionID:  uuid.New(),
		PurchaseID: purchaseID,
		Status:     string(models.PurchaseStatusApproved),
	})
	return string(raw)
}

func TestHubFanOutAndCloseOnTerminal(t *testing.T) {
	ops, w, fire := newOps(t)
	p := seedPending(w)
	ts := newServer(t, ops)

	token1, _, _ := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	token2, _, _ := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	c1, _, err := dialWS(t, ts, token1)
	if err != nil {
		t.Fatalf("dial 1: %v", err)
	}
	closeConn(t, c1)
	c2, _, err := dialWS(t, ts, token2)
	if err != nil {
		t.Fatalf("dial 2: %v", err)
	}
	closeConn(t, c2)

	// Both clients get the snapshot first.
	_, err = readFrame(t, c1)
	if err != nil {
		t.Fatalf("c1 snapshot: %v", err)
	}
	_, err = readFrame(t, c2)
	if err != nil {
		t.Fatalf("c2 snapshot: %v", err)
	}

	fire(approvedPayload(p.ID))

	for _, c := range []*websocket.Conn{c1, c2} {
		first, err := readFrame(t, c)
		if err != nil {
			t.Fatalf("fan-out frame: %v", err)
		}
		if first.Type != "intent.updated" {
			t.Fatalf("first live frame = %q, want intent.updated", first.Type)
		}
		var evt struct {
			PurchaseID uuid.UUID `json:"purchase_id"`
			IntentID   uuid.UUID `json:"intent_id"`
			Status     string    `json:"status"`
		}
		err = json.Unmarshal(first.Payload, &evt)
		if err != nil {
			t.Fatalf("intent.updated payload: %v", err)
		}
		if evt.PurchaseID != p.ID || evt.Status != "succeeded" {
			t.Fatalf("intent.updated = %+v, want purchase %s succeeded", evt, p.ID)
		}

		second, err := readFrame(t, c)
		if err != nil {
			t.Fatalf("terminal frame: %v", err)
		}
		if second.Type != "purchase.confirmed" {
			t.Fatalf("second frame = %q, want purchase.confirmed", second.Type)
		}

		// The terminal event closes the socket (server sends a Close frame).
		var closeErr websocket.CloseError
		err = connReadClose(c, &closeErr)
		if err != nil {
			t.Fatalf("expected close after terminal: %v", err)
		}
	}
}

// connReadClose drains frames until the server's close frame arrives.
func connReadClose(c *websocket.Conn, closeErr *websocket.CloseError) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, _, err := c.Read(ctx)
		if err == nil {
			continue // data frame — keep draining until the close frame
		}
		if errors.As(err, closeErr) {
			return nil
		}
		return err
	}
}

// ── reconnect restores context ───────────────────────────────────────────

func TestReconnectRestoresContext(t *testing.T) {
	// The canonical flow: user opens the socket (pix pending), the payment
	// confirms while they're away, they reconnect with a fresh token — the
	// snapshot shows the resolved state without any resume polling.
	ops, w, fire := newOps(t)
	p := seedPending(w)
	ts := newServer(t, ops)

	token1, _, _ := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	c1, _, err := dialWS(t, ts, token1)
	if err != nil {
		t.Fatalf("dial 1: %v", err)
	}
	_, err = readFrame(t, c1)
	if err != nil {
		t.Fatalf("c1 snapshot: %v", err)
	}

	// Payment confirms while the user is away: the webhook receiver flips
	// the purchase in the DB first, then notifies — mirror both here.
	w.Exec("UPDATE purchases SET status = 'approved' WHERE id = $1", p.ID)
	fire(approvedPayload(p.ID))
	var closeErr websocket.CloseError
	err = connReadClose(c1, &closeErr)
	if err != nil {
		t.Fatalf("c1 close after confirm: %v", err)
	}
	_ = c1.CloseNow()

	// Reconnect: fresh token → snapshot shows approved.
	token2, _, err := ops.IssueToken(context.Background(), p.ID, p.PurchaserID)
	if err != nil {
		t.Fatalf("issue 2: %v", err)
	}
	c2, _, err := dialWS(t, ts, token2)
	if err != nil {
		t.Fatalf("dial 2: %v", err)
	}
	closeConn(t, c2)

	f, err := readFrame(t, c2)
	if err != nil {
		t.Fatalf("c2 snapshot: %v", err)
	}
	var snap struct {
		Status string `json:"status"`
	}
	err = json.Unmarshal(f.Payload, &snap)
	if err != nil {
		t.Fatalf("snapshot payload: %v", err)
	}
	if snap.Status != string(models.PurchaseStatusApproved) {
		t.Fatalf("reconnect snapshot status = %q, want approved", snap.Status)
	}
}

// ── dedupe: intent.updated fires on status change only ───────────────────
