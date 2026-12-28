package api

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/email"
)

// NewPeople is an IdentityX that knows everyone: whoever is asked for has the
// address <their ID>@people.test.
func (w *API) NewPeople() (client *idx.Client, address string) {
	t := w.T
	t.Helper()
	mux := http.NewServeMux()
	answer := func(actor uuid.UUID) Object {
		return Object{"id": actor, "email": AddressOf(actor), "verified_at": w.verified(actor), "deactivated_at": w.ClosedAt(actor)}
	}
	mux.HandleFunc("POST /projects/{project}/actors:batch", func(rw http.ResponseWriter, r *http.Request) {
		var body struct {
			ActorIDs []uuid.UUID `json:"actor_ids"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}
		items := []Object{}
		for _, actor := range body.ActorIDs {
			if actor != w.Unknown {
				items = append(items, answer(actor))
			}
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(Object{"items": items})
	})
	mux.HandleFunc("GET /projects/{project}/actors/{actor}", func(rw http.ResponseWriter, r *http.Request) {
		id, _, _ := strings.Cut(strings.TrimSuffix(r.PathValue("actor"), ":by_email"), "@")
		actor, err := uuid.Parse(id)
		if err != nil {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(answer(actor))
	})
	mux.HandleFunc("POST /auth/deactivate", func(rw http.ResponseWriter, r *http.Request) {
		actor, err := uuid.Parse(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		if w.IdentityX != nil {
			w.IdentityX(rw, actor)
			return
		}
		w.Closed.Store(actor, time.Now())
		rw.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client, err := idx.NewClient(idx.Config{BaseURL: srv.URL, APIKey: "key", ProjectID: uuid.NewV7()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client, srv.URL
}

// ClosedAt is when someone closed their account, or nil.
func (w *API) ClosedAt(actor uuid.UUID) any {
	at, _ := w.Closed.Load(actor)
	return at
}

// verified is when someone's address was verified, which is always except for
// the ones in w.unverified.
func (w *API) verified(id uuid.UUID) *time.Time {
	if w.Unverified == id {
		return nil
	}
	return new(time.Now())
}

func AddressOf(id uuid.UUID) string { return id.String() + "@people.test" }

// mailbox is an SMTP server that keeps what it gets.
type mailbox struct {
	Mu   sync.Mutex
	Mail []letter
}

type letter struct{ To, data string }

func newMailbox(t *testing.T) (*mailbox, *email.Client) {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	box := &mailbox{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go box.serve(conn)
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	n, _ := strconv.Atoi(port)
	return box, email.NewClient(email.Config{Host: host, Port: n, From: "payssage@payssage.test"})
}

func (m *mailbox) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	say := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
	var got letter
	lines := bufio.NewScanner(conn)
	say("220 ready")
	for lines.Scan() {
		command := strings.ToUpper(lines.Text())
		switch {
		case strings.HasPrefix(command, "RCPT TO:"):
			got.To = strings.Trim(lines.Text()[len("RCPT TO:"):], "<> ")
			say("250 ok")
		case command == "DATA":
			say("354 go on")
			for lines.Scan() && lines.Text() != "." {
				got.data += lines.Text() + "\n"
			}
			m.Mu.Lock()
			m.Mail = append(m.Mail, got)
			m.Mu.Unlock()
			got = letter{}
			say("250 ok")
		case command == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

// To is the mail one person got.
func (m *mailbox) To(id uuid.UUID) (mail []string) {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	for _, l := range m.Mail {
		if l.To == AddressOf(id) {
			mail = append(mail, l.data)
		}
	}
	return mail
}
