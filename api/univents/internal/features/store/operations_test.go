package store_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	store "univents/internal/features/store"
	"univents/internal/notify"
	"univents/internal/testseed"
	"univents/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

// ── raw TCP SSE client ───────────────────────────────────────────────────

// sseClient speaks raw HTTP/1.1 to the hijacked stream: write the GET, read
// the response head, then read SSE event blocks line by line.
type sseClient struct {
	conn net.Conn
	rd   *bufio.Reader
}

func dialSSE(t *testing.T, ts *httptest.Server, editionID uuid.UUID) *sseClient {
	t.Helper()
	c, _ := dialSSEHead(t, ts, editionID, "")
	return c
}

// dialSSEHead is dialSSE plus the raw response head lines (status line and
// headers), so tests can assert what the hijacked stream actually emits.
// extraHead are raw request header lines to send (e.g. "Origin: …\r\n").
func dialSSEHead(t *testing.T, ts *httptest.Server, editionID uuid.UUID, extraHead string) (*sseClient, []string) {
	t.Helper()
	dialer := net.Dialer{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", ts.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	_, err = fmt.Fprintf(conn, "GET /editions/%s/store/stream HTTP/1.1\r\nHost: test\r\n%s\r\n", editionID, extraHead)
	if err != nil {
		t.Fatalf("write request: %v", err)
	}
	rd := bufio.NewReader(conn)
	// Response head up to the blank line.
	var head []string
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read head: %v", err)
		}
		if line == "\r\n" {
			break
		}
		head = append(head, strings.TrimRight(line, "\r\n"))
	}
	return &sseClient{conn: conn, rd: rd}, head
}

// event is one SSE block: `event: <name>` / `data: <json>` / blank line.
type event struct {
	name string
	data string
}

// readEvent parses the next SSE block. The keepalive comment line (`: ping`)
// is skipped. Blocks until data arrives or the conn dies.
func (c *sseClient) readEvent(t *testing.T) (event, bool) {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	var ev event
	var inEvent bool
	for {
		line, err := c.rd.ReadString('\n')
		if err != nil {
			return ev, false
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if inEvent {
				return ev, true
			}
		case strings.HasPrefix(line, "event: "):
			ev.name = strings.TrimPrefix(line, "event: ")
			inEvent = true
		case strings.HasPrefix(line, "data: "):
			ev.data = strings.TrimPrefix(line, "data: ")
			inEvent = true
		}
	}
}

// ── tests ────────────────────────────────────────────────────────────────

// newStore wires the store on an edition selling ten tickets, three of them
// sold, a product without a limit and an activity with room for five. fire
// replays a payload to the store the way LISTEN/NOTIFY would.
func newStore(t *testing.T) (ops *store.Operations, fx fixture, fire func(payload string)) {
	t.Helper()
	w := testseed.New(t)
	fx = fixture{World: w, edition: w.Edition(w.Event())}
	fx.ticket = w.Ticket(fx.edition, 1000, new(10))
	fx.variant = w.Variant(fx.edition, 5000, nil)
	fx.occurrence = w.Occurrence(w.Program(fx.edition, models.ProgramKindActivity), new(5))
	fx.sell(3)

	notifier := mock.Mock[store.Notifier](mock.NewMockController(t))
	ops = store.New(store.Deps{DB: w.DB, Notifier: notifier})
	handlers := mock.Captor[func(string)]()
	mock.Verify(notifier, mock.Once()).Subscribe(mock.Any[string](), handlers.Capture())
	return ops, fx, func(payload string) {
		for _, h := range handlers.Values() {
			h(payload)
		}
	}
}

type fixture struct {
	*testseed.World

	edition    *models.Edition
	ticket     *models.TicketType
	variant    *models.ProductVariant
	occurrence *models.ProgramOccurrence
}

func (fx fixture) sell(tickets int) {
	fx.Items(fx.Purchase(fx.edition, models.PurchaseStatusApproved),
		models.PurchaseItem{ItemType: models.PurchaseItemTypeTicket, ItemID: fx.ticket.ID, Quantity: tickets})
}

// wantStock checks a stock listing against what newStore sells.
func wantStock(t *testing.T, fx fixture, items []models.StoreStockItem) {
	t.Helper()
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	byID := map[uuid.UUID]models.StoreStockItem{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if s := byID[fx.ticket.ID]; s.ItemType != "ticket" || s.Stock == nil || *s.Stock != 7 {
		t.Fatalf("ticket = %+v, want ticket stock 7 (10-3)", s)
	}
	if s := byID[fx.variant.ID]; s.ItemType != "product" || s.Stock != nil {
		t.Fatalf("unlimited variant = %+v, want product stock null", s)
	}
	if s := byID[fx.occurrence.ID]; s.ItemType != "program_occurrence" || s.Stock == nil || *s.Stock != 5 {
		t.Fatalf("occurrence = %+v, want program_occurrence stock 5", s)
	}
}

func TestListEditionStoreStock(t *testing.T) {
	ops, fx, _ := newStore(t)
	items, err := ops.ListEditionStoreStock(context.Background(), fx.edition.ID)
	if err != nil {
		t.Fatalf("ListEditionStoreStock: %v", err)
	}
	wantStock(t, fx, items)

	_, err = ops.ListEditionStoreStock(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("unknown edition: want error, got nil")
	}
}

// serve is a server streaming an edition's stock, behind a middleware.
func serve(t *testing.T, ops *store.Operations, editionID uuid.UUID, middleware func(http.Handler) http.Handler) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ops.ServeStream(w, r, editionID)
	})))
	t.Cleanup(ts.Close)
	return ts
}

func plain(next http.Handler) http.Handler { return next }

func TestSSEDeltaRecomputesStockFromDB(t *testing.T) {
	ops, fx, fire := newStore(t)
	c := dialSSE(t, serve(t, ops, fx.edition.ID, plain), fx.edition.ID)
	if ev, ok := c.readEvent(t); !ok || ev.name != "snapshot" {
		t.Fatal("no snapshot first")
	}

	// A purchase reserves 4 units → the relay re-reads and broadcasts the
	// recomputed number (7-4=3), never a publisher-provided value.
	fx.sell(4)
	raw, _ := json.Marshal(notify.StockNotification{
		Kind:      notify.KindStock,
		EditionID: fx.edition.ID,
		ItemIDs:   []uuid.UUID{fx.ticket.ID},
	})
	fire(string(raw))

	ev, ok := c.readEvent(t)
	if !ok {
		t.Fatal("no delta event")
	}
	if ev.name != "stock" {
		t.Fatalf("event name = %q, want stock", ev.name)
	}
	var delta models.StoreStockItem
	err := json.Unmarshal([]byte(ev.data), &delta)
	if err != nil {
		t.Fatalf("delta data: %v", err)
	}
	if delta.ID != fx.ticket.ID || delta.ItemType != "ticket" || delta.Stock == nil || *delta.Stock != 3 {
		t.Fatalf("delta = %+v, want ticket stock 3 (recomputed from DB)", delta)
	}
}
