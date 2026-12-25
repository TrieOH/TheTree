package app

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

// newPeople is an IdentityX that knows everyone: whoever is asked for has the
// address <their ID>@people.test.
func (w *world) newPeople() (client *idx.Client, address string) {
	t := w.t
	t.Helper()
	mux := http.NewServeMux()
	answer := func(actor uuid.UUID) object {
		return object{"id": actor, "email": addressOf(actor), "verified_at": w.verified(actor), "deactivated_at": w.closedAt(actor)}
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
		items := []object{}
		for _, actor := range body.ActorIDs {
			if actor != w.unknown {
				items = append(items, answer(actor))
			}
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(object{"items": items})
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
		if w.identityX != nil {
			w.identityX(rw, actor)
			return
		}
		w.closed.Store(actor, time.Now())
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

// closedAt is when someone closed their account, or nil.
func (w *world) closedAt(actor uuid.UUID) any {
	at, _ := w.closed.Load(actor)
	return at
}

// verified is when someone's address was verified, which is always except for
// the ones in w.unverified.
func (w *world) verified(id uuid.UUID) *time.Time {
	if w.unverified == id {
		return nil
	}
	return new(time.Now())
}

func addressOf(id uuid.UUID) string { return id.String() + "@people.test" }

// mailbox is an SMTP server that keeps what it gets.
type mailbox struct {
	mu   sync.Mutex
	mail []letter
}

type letter struct{ to, data string }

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
			got.to = strings.Trim(lines.Text()[len("RCPT TO:"):], "<> ")
			say("250 ok")
		case command == "DATA":
			say("354 go on")
			for lines.Scan() && lines.Text() != "." {
				got.data += lines.Text() + "\n"
			}
			m.mu.Lock()
			m.mail = append(m.mail, got)
			m.mu.Unlock()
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

// to is the mail one person got.
func (m *mailbox) to(id uuid.UUID) (mail []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range m.mail {
		if l.to == addressOf(id) {
			mail = append(mail, l.data)
		}
	}
	return mail
}
