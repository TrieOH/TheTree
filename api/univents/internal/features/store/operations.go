package store

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"univents/internal/notify"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"
)

type Notifier interface {
	Subscribe(channel string, handler func(payload string))
}

type AvailabilityReader interface {
	Availability(ctx context.Context, editionID uuid.UUID) ([]models.ItemAvailability, error)
}

type EditionRepo interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.Edition, error)
}

type Deps struct {
	Avail    AvailabilityReader
	Editions EditionRepo
	Notifier Notifier
}

type Operations struct {
	Deps

	manager *RelayManager
}

func New(d Deps) *Operations {
	return &Operations{Deps: d, manager: newRelayManager(d.Avail, d.Notifier)}
}

// Stock returns every purchasable item's current available count in the edition (nil = unlimited).
func (o *Operations) Stock(ctx context.Context, editionID uuid.UUID) ([]stockItem, error) {
	_, err := o.Editions.GetByID(ctx, editionID)
	if err != nil {
		return nil, err
	}
	avail, err := o.Avail.Availability(ctx, editionID)
	if err != nil {
		return nil, err
	}
	items := make([]stockItem, 0, len(avail))
	for _, a := range avail {
		items = append(items, stockItem{
			ID:       a.ItemID,
			ItemType: string(a.ItemType),
			Stock:    available(a),
		})
	}
	return items, nil
}

// ServeStream hijacks the connection to serve a long-lived close-delimited SSE stream of edition stock.
func (o *Operations) ServeStream(w http.ResponseWriter, r *http.Request, editionID uuid.UUID) {
	_, err := o.Editions.GetByID(r.Context(), editionID)
	if err != nil {
		http.Error(w, "edition not found", http.StatusNotFound)
		return
	}

	stream, err := newSSEStream(w)
	if err != nil {
		telemetry.Log().ErrorContext(r.Context(), "store: hijack failed", telemetry.Err(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	relay := o.manager.relayFor(editionID)
	sub := relay.subscribe(stream)
	defer sub.close()

	err = o.writeSnapshot(r.Context(), stream, editionID)
	if err != nil {
		sub.close()
		return
	}

	go stream.keepalive()
	stream.waitClosed()
}

func (o *Operations) writeSnapshot(ctx context.Context, stream *sseStream, editionID uuid.UUID) error {
	avail, err := o.Avail.Availability(ctx, editionID)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "store: snapshot availability read failed",
			slog.String("edition_id", editionID.String()),
			telemetry.Err(err))
		return err
	}

	items := make([]stockItem, 0, len(avail))
	for _, a := range avail {
		items = append(items, stockItem{
			ID:       a.ItemID,
			ItemType: string(a.ItemType),
			Stock:    available(a),
		})
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return stream.event("snapshot", raw)
}

// stockItem is the SSE stock payload; item_type disambiguates IDs across catalogs.
type stockItem struct {
	ID       uuid.UUID `json:"id"`
	ItemType string    `json:"item_type"`
	Stock    *int      `json:"stock"`
}

func available(a models.ItemAvailability) *int {
	if a.BaseQuantity == nil {
		return nil
	}
	avail := new(*a.BaseQuantity - int(a.ReservedQuantity))
	return avail
}

// RelayManager fans out stock notifications to one lazily created Relay per edition.
type RelayManager struct {
	avail    AvailabilityReader
	notifier Notifier

	mu     sync.Mutex
	relays map[uuid.UUID]*Relay
}

func newRelayManager(avail AvailabilityReader, notifier Notifier) *RelayManager {
	m := &RelayManager{
		avail:    avail,
		notifier: notifier,
		relays:   make(map[uuid.UUID]*Relay),
	}
	notifier.Subscribe(notify.Channel, func(payload string) {
		go m.handleStock(payload)
	})
	return m
}

func (m *RelayManager) relayFor(editionID uuid.UUID) *Relay {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.relays[editionID]; ok {
		return r
	}
	r := &Relay{editionID: editionID, avail: m.avail, manager: m}
	m.relays[editionID] = r
	return r
}

func (m *RelayManager) handleStock(payload string) {
	kind, stock, _ := notify.Parse(payload)
	if kind != notify.KindStock || stock == nil || len(stock.ItemIDs) == 0 {
		return
	}

	m.mu.Lock()
	relay, ok := m.relays[stock.EditionID]
	m.mu.Unlock()
	if !ok {
		return
	}
	relay.broadcast(stock)
}

func (m *RelayManager) drop(relay *Relay) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.relays[relay.editionID]; ok && r == relay {
		delete(m.relays, relay.editionID)
	}
}

// Relay broadcasts stock deltas to all SSE streams subscribed to an edition.
type Relay struct {
	editionID uuid.UUID
	avail     AvailabilityReader
	manager   *RelayManager

	mu    sync.Mutex
	conns map[*sseStream]struct{}
}

func (r *Relay) subscribe(s *sseStream) *subscription {
	r.mu.Lock()
	if r.conns == nil {
		r.conns = make(map[*sseStream]struct{})
	}
	r.conns[s] = struct{}{}
	r.mu.Unlock()
	return &subscription{relay: r, stream: s}
}

type subscription struct {
	relay  *Relay
	stream *sseStream
}

func (s *subscription) close() {
	r := s.relay
	r.mu.Lock()
	delete(r.conns, s.stream)
	empty := len(r.conns) == 0
	r.mu.Unlock()
	if empty {
		r.manager.drop(r)
	}
}

// broadcast re-queries availability for the notified item IDs and sends one stock event per item.
func (r *Relay) broadcast(stock *notify.StockNotification) {
	availability, err := r.avail.Availability(context.Background(), r.editionID)
	if err != nil {
		telemetry.Log().ErrorContext(context.Background(), "store: relay availability read failed",
			slog.String("edition_id", r.editionID.String()),
			telemetry.Err(err))
		return
	}

	affected := make(map[uuid.UUID]models.ItemAvailability, len(stock.ItemIDs))
	for _, a := range availability {
		if slices.Contains(stock.ItemIDs, a.ItemID) {
			affected[a.ItemID] = a
		}
	}
	if len(affected) == 0 {
		return
	}

	r.mu.Lock()
	conns := make([]*sseStream, 0, len(r.conns))
	for c := range r.conns {
		conns = append(conns, c)
	}
	r.mu.Unlock()

	for _, a := range affected {
		raw, err := json.Marshal(stockItem{ID: a.ItemID, ItemType: string(a.ItemType), Stock: available(a)})
		if err != nil {
			continue
		}
		for _, c := range conns {
			_ = c.event("stock", raw)
		}
	}
}

// sseKeepaliveIntervalNS is atomic so tests can shorten it without racing active streams.
var sseKeepaliveIntervalNS atomic.Int64

func init() { sseKeepaliveIntervalNS.Store(int64(30 * time.Second)) }

// sseStream is a hijacked close-delimited HTTP/1.1 SSE stream. Hijacking
// bypasses middleware response wrappers (no Flush) and the server WriteTimeout.
type sseStream struct {
	conn net.Conn
	bw   *bufio.Writer
	mu   sync.Mutex

	done      chan struct{}
	closeOnce sync.Once
}

// corsResponseHeaders are copied from the ResponseWriter before Hijack discards
// it so cross-origin EventSource requests pass CORS. Content-Length and
// Transfer-Encoding are omitted because the body is close-delimited.
var corsResponseHeaders = []string{
	"Access-Control-Allow-Origin",
	"Access-Control-Allow-Credentials",
	"Access-Control-Expose-Headers",
	"Vary",
}

// newSSEStream hijacks the connection and writes the SSE response head.
// Write/flush errors occur after hijack, when the ResponseWriter can no longer be used.
func newSSEStream(w http.ResponseWriter) (*sseStream, error) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("response writer does not support hijacking")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	bw := rw.Writer

	head := strings.Builder{}
	head.WriteString("HTTP/1.1 200 OK\r\n")
	for _, name := range corsResponseHeaders {
		for _, v := range w.Header().Values(name) {
			head.WriteString(name + ": " + v + "\r\n")
		}
	}
	head.WriteString("Content-Type: text/event-stream; charset=utf-8\r\n" +
		"Cache-Control: no-store\r\n" +
		"Connection: keep-alive\r\n" +
		"X-Accel-Buffering: no\r\n" +
		"\r\n")
	_, err = bw.WriteString(head.String())
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	err = bw.Flush()
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &sseStream{conn: conn, bw: bw, done: make(chan struct{})}, nil
}

func (s *sseStream) event(name string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := fmt.Fprintf(s.bw, "event: %s\n", name)
	if err != nil {
		return err
	}
	for _, line := range splitLines(data) {
		_, err := fmt.Fprintf(s.bw, "data: %s\n", line)
		if err != nil {
			return err
		}
	}
	_, err = s.bw.WriteString("\n")
	if err != nil {
		return err
	}
	return s.bw.Flush()
}

func (s *sseStream) keepalive() {
	t := time.NewTicker(time.Duration(sseKeepaliveIntervalNS.Load()))
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.mu.Lock()
			_, _ = s.bw.WriteString(": ping\n\n")
			err := s.bw.Flush()
			s.mu.Unlock()
			if err != nil {
				s.close()
				return
			}
		case <-s.done:
			return
		}
	}
}

func (s *sseStream) waitClosed() {
	buf := make([]byte, 1)
	_, _ = s.conn.Read(buf)
	s.close()
}

func (s *sseStream) close() {
	s.closeOnce.Do(func() {
		close(s.done)
		_ = s.conn.Close()
	})
}

func splitLines(b []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			lines = append(lines, b[start:i])
			start = i + 1
		}
	}
	return append(lines, b[start:])
}

func (o *Operations) ListEditionStoreStock(ctx context.Context, editionID uuid.UUID) ([]models.StoreStockItem, error) {
	items, err := o.Stock(ctx, editionID)
	if err != nil {
		return nil, err
	}
	data := make([]models.StoreStockItem, 0, len(items))
	for _, it := range items {
		data = append(data, models.StoreStockItem{
			ID:       it.ID,
			ItemType: it.ItemType,
			Stock:    it.Stock,
		})
	}
	return data, nil
}
