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
	"sync"
	"time"
	"univents/internal/notify"
	"univents/internal/purchasing"
	"univents/internal/sqlc"
	"univents/models"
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

type Deps struct {
	DB       *sqlc.DB
	Intents  purchasing.IntentClient
	Notifier Notifier
}

type Operations struct {
	Deps

	hub *Hub
}

func New(d Deps) *Operations {
	o := &Operations{Deps: d, hub: newHub(d.DB, d.Intents)}
	d.Notifier.Subscribe(notify.Channel, func(payload string) {
		go o.hub.handleNotification(payload)
	})
	return o
}

// IssueToken creates a one-time WS handshake token for the purchase owner,
// storing only its SHA-256 hash.
func (o *Operations) IssueToken(ctx context.Context, purchaseID, userID uuid.UUID) (string, time.Time, error) {
	_, err := o.DB.GetPurchaseByIDForOwner(ctx, sqlc.GetPurchaseByIDForOwnerParams{ID: purchaseID, PurchaserID: userID})
	if err != nil {
		return "", time.Time{}, err
	}

	raw, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expires := time.Now().UTC().Add(tokenTTL)
	_, err = o.DB.CreateWsToken(ctx, sqlc.CreateWsTokenParams{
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

func (o *Operations) GetWsToken(ctx context.Context, caller *idx.Identity, purchaseID uuid.UUID) (*models.WsTokenView, error) {
	token, expiresAt, err := o.IssueToken(ctx, purchaseID, caller.Sub.ID)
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
	PurchaseID    uuid.UUID                 `json:"purchase_id"`
	EditionID     uuid.UUID                 `json:"edition_id"`
	Status        models.PurchaseStatus     `json:"status"`
	StatusReason  *string                   `json:"status_reason,omitempty"`
	TotalCents    int64                     `json:"total_cents"`
	Currency      string                    `json:"currency"`
	PaymentMethod *string                   `json:"payment_method,omitempty"`
	IntentID      *uuid.UUID                `json:"intent_id,omitempty"`
	IntentStatus  *string                   `json:"intent_status,omitempty"`
	Items         []models.PurchaseItemView `json:"items"`
	QRCode        *string                   `json:"qr_code,omitempty"`
	QRCodeBase64  *string                   `json:"qr_code_base64,omitempty"`
	ExpiresAt     time.Time                 `json:"expires_at"`
	CreatedAt     time.Time                 `json:"created_at"`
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
	db      *sqlc.DB
	intents purchasing.IntentClient

	mu         sync.Mutex
	clients    map[uuid.UUID]map[*client]struct{}
	intentIDs  map[uuid.UUID]*uuid.UUID
	lastStatus map[uuid.UUID]string
}

func newHub(db *sqlc.DB, intents purchasing.IntentClient) *Hub {
	return &Hub{
		db:         db,
		intents:    intents,
		clients:    make(map[uuid.UUID]map[*client]struct{}),
		intentIDs:  make(map[uuid.UUID]*uuid.UUID),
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
		h.intentIDs[purchase.ID] = purchase.PayssageIntentID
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
	intentID := h.intentIDs[purchase.PurchaseID]
	statusChanged := h.lastStatus[purchase.PurchaseID] != purchase.Status
	h.lastStatus[purchase.PurchaseID] = purchase.Status
	h.mu.Unlock()

	if intentID == nil {
		p, err := h.db.GetPurchaseByID(context.Background(), purchase.PurchaseID)
		if err == nil {
			intentID = p.PayssageIntentID
		}
	}

	frames := h.framesFor(purchase.Status, purchase.PurchaseID, intentID, statusChanged)
	h.enqueue(clients, frames)
}

// resolution is how the socket tells a purchase's final status: the intent's
// new status, "" when it has none to tell, and the terminal frame, with the
// provider's detail when something went wrong.
type resolution struct {
	intent string
	frame  string
	detail bool
}

var resolutions = map[string]resolution{
	string(models.PurchaseStatusApproved):  {intent: "succeeded", frame: frameConfirmed},
	string(models.PurchaseStatusCancelled): {intent: "cancelled", frame: frameCancelled, detail: true},
	string(models.PurchaseStatusFailed):    {intent: "failed", frame: frameFailed, detail: true},
	string(models.PurchaseStatusRejected):  {intent: "rejected", frame: frameRejected, detail: true},
	string(models.PurchaseStatusExpired):   {frame: frameExpired},
}

// framesFor maps a purchase status to outbound frames: intent.updated, when
// the purchase has an intent and its status changed, and the terminal
// purchase frame.
func (h *Hub) framesFor(status string, purchaseID uuid.UUID, intentID *uuid.UUID, statusChanged bool) []outbound {
	r, ok := resolutions[status]
	if !ok {
		telemetry.Log().WarnContext(context.Background(), "ws: unhandled purchase status in notification",
			slog.String("status", status),
			slog.String("purchase_id", purchaseID.String()))
		return nil
	}
	var frames []outbound
	if r.intent != "" && intentID != nil && statusChanged {
		frames = append(frames, outbound{data: mustFrame(frameIntent, intentUpdatedPayload{purchaseID, *intentID, r.intent})})
	}
	payload := purchaseEventPayload{PurchaseID: purchaseID}
	if r.detail && intentID != nil {
		payload.StatusDetail = h.statusDetail(*intentID)
	}
	return append(frames, outbound{data: mustFrame(r.frame, payload), terminal: true})
}

// statusDetail fetches the provider's status_detail for cancelled, failed, or rejected frames (best-effort).
func (h *Hub) statusDetail(intentID uuid.UUID) *string {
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

	tok, err := o.DB.ConsumeWsToken(r.Context(), hashToken(raw))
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

	purchase, err := o.DB.GetPurchaseByID(r.Context(), tok.PurchaseID)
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
	items, err := o.DB.ListPurchaseItemsByPurchase(ctx, purchase.ID)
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
		IntentStatus:  purchasing.IntentStatus(ctx, o.Intents, purchase),
		Items:         purchasing.ItemViews(items),
		QRCode:        purchase.QRCode,
		QRCodeBase64:  purchase.QRCodeBase64,
		ExpiresAt:     purchase.ExpiresAt,
		CreatedAt:     purchase.CreatedAt,
	}
	return marshalFrame(frameSnapshot, payload)
}
