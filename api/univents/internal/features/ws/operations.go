package ws

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	payssage "sdk/payssage"
	"sync"
	"time"
	"univents/internal/notify"
	"univents/models"
	"univents/ports"
	"uuid"

	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"

	"github.com/coder/websocket"
)

const tokenTTL = 10 * time.Minute

const tokenBytes = 32

type Notifier interface {
	Subscribe(channel string, handler func(payload string))
}

type IntentClient interface {
	GetIntent(ctx context.Context, intentID uuid.UUID) (*payssage.Intent, error)
}

type Deps struct {
	Tokens    ports.WsTokenRepo
	Purchases ports.PurchaseRepo
	Intents   IntentClient
	Notifier  Notifier
}

type Operations struct {
	Deps

	hub              *Hub
	intentAttempts   int
	intentRetryDelay time.Duration
}

func New(d Deps) *Operations {
	o := &Operations{
		Deps:             d,
		intentAttempts:   3,
		intentRetryDelay: 250 * time.Millisecond,
	}
	o.hub = newHub(d.Purchases, d.Intents)
	d.Notifier.Subscribe(notify.Channel, func(payload string) {
		go o.hub.handleNotification(payload)
	})
	return o
}

func (o *Operations) SetIntentRetry(attempts int, delay time.Duration) {
	o.intentAttempts = attempts
	o.intentRetryDelay = delay
}

// IssueToken creates a one-time WS handshake token for the purchase owner,
// storing only its SHA-256 hash.
func (o *Operations) IssueToken(ctx context.Context, purchaseID, userID uuid.UUID) (string, time.Time, error) {
	_, err := o.Purchases.GetByIDForOwner(ctx, purchaseID, userID)
	if err != nil {
		return "", time.Time{}, err
	}

	raw, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expires := time.Now().UTC().Add(tokenTTL)
	_, err = o.Tokens.Create(ctx, &models.WsToken{
		PurchaseID: purchaseID,
		UserID:     userID,
		TokenHash:  hashToken(raw),
		ExpiresAt:  expires,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return raw, expires, nil
}

func (o *Operations) GetWsToken(ctx context.Context, purchaseID uuid.UUID) (*models.WsTokenView, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	token, expiresAt, err := o.IssueToken(ctx, purchaseID, ident.Sub.ID)
	if err != nil {
		return nil, err
	}
	return &models.WsTokenView{Token: token, ExpiresAt: expiresAt}, nil
}

func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

const (
	frameSnapshot  = "purchase.snapshot"
	frameIntent    = "intent.updated"
	frameConfirmed = "purchase.confirmed"
	frameExpired   = "purchase.expired"
	frameCancelled = "purchase.cancelled"
	frameFailed    = "purchase.failed"
	frameRejected  = "purchase.rejected"
)

const (
	intentSucceeded = "succeeded"
	intentCancelled = "cancelled"
	intentFailed    = "failed"
	intentRejected  = "rejected"
)

type frame struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func marshalFrame(typ string, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(frame{Type: typ, Payload: raw})
}

type snapshotPayload struct {
	PurchaseID    uuid.UUID             `json:"purchase_id"`
	EditionID     uuid.UUID             `json:"edition_id"`
	Status        models.PurchaseStatus `json:"status"`
	StatusReason  *string               `json:"status_reason,omitempty"`
	TotalCents    int64                 `json:"total_cents"`
	Currency      string                `json:"currency"`
	PaymentMethod *string               `json:"payment_method,omitempty"`
	IntentID      *uuid.UUID            `json:"intent_id,omitempty"`
	IntentStatus  *string               `json:"intent_status,omitempty"`
	Items         []snapshotItem        `json:"items"`
	QRCode        *string               `json:"qr_code,omitempty"`
	QRCodeBase64  *string               `json:"qr_code_base64,omitempty"`
	ExpiresAt     time.Time             `json:"expires_at"`
	CreatedAt     time.Time             `json:"created_at"`
}

type snapshotItem struct {
	ItemType       models.PurchaseItemType `json:"item_type"`
	ItemID         uuid.UUID               `json:"item_id"`
	Quantity       int                     `json:"quantity"`
	UnitPriceCents int64                   `json:"unit_price_cents"`
}

// intentUpdatedPayload is pushed on intent status changes (succeeded, cancelled, failed, or rejected).
type intentUpdatedPayload struct {
	PurchaseID uuid.UUID `json:"purchase_id"`
	IntentID   uuid.UUID `json:"intent_id"`
	Status     string    `json:"status"`
}

// purchaseEventPayload is sent for terminal purchase frames (confirmed, expired, cancelled, failed, rejected).
type purchaseEventPayload struct {
	PurchaseID   uuid.UUID `json:"purchase_id"`
	StatusDetail *string   `json:"status_detail,omitempty"`
}

const (
	pingInterval = 30 * time.Second
	pongWait     = 15 * time.Second
	writeTimeout = 10 * time.Second
	sendBuffer   = 32
)

// Hub fans out purchase notifications to connected WebSockets and closes
// sockets after delivering a terminal event (confirmed, expired, cancelled, failed, or rejected).
type Hub struct {
	purchases ports.PurchaseRepo
	intents   IntentClient

	mu         sync.Mutex
	clients    map[uuid.UUID]map[*client]struct{}
	intentIDs  map[uuid.UUID]uuid.UUID
	lastStatus map[uuid.UUID]string
}

func newHub(purchases ports.PurchaseRepo, intents IntentClient) *Hub {
	return &Hub{
		purchases:  purchases,
		intents:    intents,
		clients:    make(map[uuid.UUID]map[*client]struct{}),
		intentIDs:  make(map[uuid.UUID]uuid.UUID),
		lastStatus: make(map[uuid.UUID]string),
	}
}

type client struct {
	purchaseID uuid.UUID
	conn       *websocket.Conn
	send       chan outbound
	done       chan struct{}
	closeOnce  sync.Once
}

type outbound struct {
	typ      string
	data     []byte
	terminal bool
}

func (c *client) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.conn.CloseNow()
	})
}

func (h *Hub) register(conn *websocket.Conn, purchase *models.Purchase) *client {
	c := &client{
		purchaseID: purchase.ID,
		conn:       conn,
		send:       make(chan outbound, sendBuffer),
		done:       make(chan struct{}),
	}
	h.mu.Lock()
	if h.clients[purchase.ID] == nil {
		h.clients[purchase.ID] = make(map[*client]struct{})
	}
	h.clients[purchase.ID][c] = struct{}{}
	if purchase.PayssageIntentID != nil {
		h.intentIDs[purchase.ID] = *purchase.PayssageIntentID
	}
	h.mu.Unlock()
	return c
}

func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.clients[c.purchaseID]
	if _, ok := set[c]; !ok {
		return
	}
	delete(set, c)
	if len(set) == 0 {
		delete(h.clients, c.purchaseID)
		delete(h.intentIDs, c.purchaseID)
		delete(h.lastStatus, c.purchaseID)
	}
}

func (h *Hub) serveClient(c *client) {
	readCtx := c.conn.CloseRead(context.Background())
	go func() {
		<-readCtx.Done()
		c.close()
	}()
	go h.keepalive(c)

	for {
		select {
		case msg := <-c.send:
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := c.conn.Write(ctx, websocket.MessageText, msg.data)
			cancel()
			if err != nil {
				h.unregister(c)
				c.close()
				return
			}
			if msg.terminal {
				_ = c.conn.Close(websocket.StatusNormalClosure, "purchase resolved")
				h.unregister(c)
				c.close()
				return
			}
		case <-c.done:
			return
		}
	}
}

func (h *Hub) keepalive(c *client) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), pongWait)
			err := c.conn.Ping(ctx)
			cancel()
			if err != nil {
				h.unregister(c)
				c.close()
				return
			}
		case <-c.done:
			return
		}
	}
}

func (h *Hub) handleNotification(payload string) {
	kind, _, purchase := notify.Parse(payload)
	if kind != notify.KindPurchase || purchase == nil {
		return
	}

	h.mu.Lock()
	clients := make([]*client, 0, len(h.clients[purchase.PurchaseID]))
	for c := range h.clients[purchase.PurchaseID] {
		clients = append(clients, c)
	}
	if len(clients) == 0 {
		h.mu.Unlock()
		return
	}
	intentID, hasIntent := h.intentIDs[purchase.PurchaseID]
	statusChanged := h.lastStatus[purchase.PurchaseID] != purchase.Status
	h.lastStatus[purchase.PurchaseID] = purchase.Status
	h.mu.Unlock()

	if !hasIntent {
		p, err := h.purchases.GetByID(context.Background(), purchase.PurchaseID)
		if err == nil && p.PayssageIntentID != nil {
			intentID, hasIntent = *p.PayssageIntentID, true
		}
	}

	frames := h.framesFor(purchase.Status, purchase.PurchaseID, intentID, hasIntent, statusChanged)
	h.enqueue(clients, frames)
}

// framesFor maps a purchase status to outbound frames: approved, cancelled,
// failed, and rejected emit intent.updated (on status change) followed by a
// terminal purchase frame; expired emits only purchase.expired.
func (h *Hub) framesFor(status string, purchaseID, intentID uuid.UUID, hasIntent, statusChanged bool) []outbound {
	//nolint:exhaustive // derived from the notifier's purchase status string
	switch models.PurchaseStatus(status) {
	case models.PurchaseStatusApproved:
		frames := make([]outbound, 0, 2)
		if hasIntent && statusChanged {
			frames = append(frames, h.intentFrame(intentUpdatedPayload{purchaseID, intentID, intentSucceeded}))
		}
		frames = append(frames, h.terminalFrame(frameConfirmed, purchaseEventPayload{PurchaseID: purchaseID}))
		return frames
	case models.PurchaseStatusCancelled:
		frames := make([]outbound, 0, 2)
		if hasIntent && statusChanged {
			frames = append(frames, h.intentFrame(intentUpdatedPayload{purchaseID, intentID, intentCancelled}))
		}
		frames = append(frames, h.terminalFrame(frameCancelled, purchaseEventPayload{
			PurchaseID:   purchaseID,
			StatusDetail: h.statusDetail(intentID, hasIntent),
		}))
		return frames
	case models.PurchaseStatusFailed:
		frames := make([]outbound, 0, 2)
		if hasIntent && statusChanged {
			frames = append(frames, h.intentFrame(intentUpdatedPayload{purchaseID, intentID, intentFailed}))
		}
		frames = append(frames, h.terminalFrame(frameFailed, purchaseEventPayload{
			PurchaseID:   purchaseID,
			StatusDetail: h.statusDetail(intentID, hasIntent),
		}))
		return frames
	case models.PurchaseStatusRejected:
		frames := make([]outbound, 0, 2)
		if hasIntent && statusChanged {
			frames = append(frames, h.intentFrame(intentUpdatedPayload{purchaseID, intentID, intentRejected}))
		}
		frames = append(frames, h.terminalFrame(frameRejected, purchaseEventPayload{
			PurchaseID:   purchaseID,
			StatusDetail: h.statusDetail(intentID, hasIntent),
		}))
		return frames
	case models.PurchaseStatusExpired:
		return []outbound{h.terminalFrame(frameExpired, purchaseEventPayload{PurchaseID: purchaseID})}
	default:
		telemetry.Log().WarnContext(context.Background(), "ws: unhandled purchase status in notification",
			slog.String("status", status),
			slog.String("purchase_id", purchaseID.String()))
		return nil
	}
}

// statusDetail fetches the provider's status_detail for cancelled, failed, or rejected frames (best-effort).
func (h *Hub) statusDetail(intentID uuid.UUID, hasIntent bool) *string {
	if !hasIntent {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	intent, err := h.intents.GetIntent(ctx, intentID)
	if err != nil {
		telemetry.Log().WarnContext(ctx, "ws: intent status_detail unavailable", telemetry.Err(err))
		return nil
	}
	return intent.StatusDetail
}

func (h *Hub) enqueue(clients []*client, frames []outbound) {
	for _, c := range clients {
	forFrame:
		for _, f := range frames {
			select {
			case c.send <- f:
			default:
				h.unregister(c)
				c.close()
				break forFrame
			}
		}
	}
}

func (h *Hub) intentFrame(payload intentUpdatedPayload) outbound {
	return outbound{typ: frameIntent, data: mustFrame(frameIntent, payload)}
}

func (h *Hub) terminalFrame(typ string, payload purchaseEventPayload) outbound {
	return outbound{typ: typ, data: mustFrame(typ, payload), terminal: true}
}

func mustFrame(typ string, payload any) []byte {
	b, err := marshalFrame(typ, payload)
	if err != nil {
		telemetry.Log().ErrorContext(context.Background(), "ws: marshal frame", slog.String("type", typ), telemetry.Err(err))
		panic(err)
	}
	return b
}

// ServeWS consumes the one-time query token, upgrades the connection, sends a
// purchase snapshot, and relays live frames until a terminal event.
func (o *Operations) ServeWS(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("token")
	if raw == "" {
		http.Error(w, "missing token", http.StatusBadRequest)
		return
	}

	tok, err := o.Tokens.Consume(r.Context(), hashToken(raw))
	if err != nil {
		telemetry.Log().ErrorContext(r.Context(), "ws: token consume failed",
			slog.String("purchase_id", r.URL.Query().Get("purchase_id")),
			telemetry.Err(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if tok == nil {
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)
		return
	}

	purchase, err := o.Purchases.GetByID(r.Context(), tok.PurchaseID)
	if err != nil {
		http.Error(w, "purchase not found", http.StatusNotFound)
		return
	}

	// Auth is the one-time token; browsers pass CORS and non-browser clients send no Origin.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}

	c := o.hub.register(conn, purchase)
	defer o.hub.unregister(c)

	// Register before the snapshot: any live event landing while the
	// snapshot is built is queued and delivered after it, so the client
	// never misses a terminal event behind a stale snapshot.
	snap, err := o.snapshot(r.Context(), purchase)
	if err != nil {
		telemetry.Log().ErrorContext(r.Context(), "ws: snapshot build failed",
			slog.String("purchase_id", purchase.ID.String()),
			telemetry.Err(err))
		_ = conn.Close(websocket.StatusInternalError, "snapshot failed")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	err = conn.Write(ctx, websocket.MessageText, snap)
	cancel()
	if err != nil {
		return
	}

	o.hub.serveClient(c)
}

func (o *Operations) snapshot(ctx context.Context, purchase *models.Purchase) ([]byte, error) {
	items, err := o.Purchases.ListItemsByPurchase(ctx, purchase.ID)
	if err != nil {
		return nil, err
	}

	payload := snapshotPayload{
		PurchaseID:    purchase.ID,
		EditionID:     purchase.EditionID,
		Status:        purchase.Status,
		StatusReason:  purchase.StatusReason,
		TotalCents:    purchase.TotalCents,
		Currency:      purchase.Currency,
		PaymentMethod: purchase.PaymentMethod,
		IntentID:      purchase.PayssageIntentID,
		Items:         make([]snapshotItem, 0, len(items)),
		QRCode:        purchase.QRCode,
		QRCodeBase64:  purchase.QRCodeBase64,
		ExpiresAt:     purchase.ExpiresAt,
		CreatedAt:     purchase.CreatedAt,
	}
	for _, item := range items {
		payload.Items = append(payload.Items, snapshotItem{
			ItemType:       item.ItemType,
			ItemID:         item.ItemID,
			Quantity:       item.Quantity,
			UnitPriceCents: item.UnitPriceCents,
		})
	}
	if purchase.Status == models.PurchaseStatusPending && purchase.PayssageIntentID != nil {
		payload.IntentStatus = o.intentStatus(ctx, *purchase.PayssageIntentID)
	}
	return marshalFrame(frameSnapshot, payload)
}

func (o *Operations) intentStatus(ctx context.Context, intentID uuid.UUID) *string {
	var lastErr error
	for attempt := 1; attempt <= o.intentAttempts; attempt++ {
		intent, err := o.Intents.GetIntent(ctx, intentID)
		if err == nil {
			return new(string(intent.Status))
		}
		lastErr = err
		if attempt < o.intentAttempts {
			select {
			case <-ctx.Done():
				telemetry.Log().WarnContext(ctx, "ws: intent status fetch cancelled",
					slog.String("intent_id", intentID.String()),
					telemetry.Err(ctx.Err()))
				return nil
			case <-time.After(o.intentRetryDelay):
			}
		}
	}
	telemetry.Log().ErrorContext(ctx, "ws: intent status unavailable after retries — degrading (purchases table remains the source of truth)",
		slog.String("intent_id", intentID.String()),
		slog.Int("attempts", o.intentAttempts),
		telemetry.Err(lastErr))
	return nil
}
