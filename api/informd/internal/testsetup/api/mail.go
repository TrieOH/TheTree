package api

import (
	"bufio"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TrieOH/ts/kit/email"
)

// Sent runs the jobs that wait, and is the emails sent so far.
func (w *API) Sent() []Letter {
	w.T.Helper()
	w.Jobs.Work(w.T)
	w.mail.mu.Lock()
	defer w.mail.mu.Unlock()
	return slices.Clone(w.mail.mail)
}

// mailbox is an SMTP server that keeps what it gets.
type mailbox struct {
	mu   sync.Mutex
	mail []Letter
}

// Letter is one email, headers and all.
type Letter struct{ To, Data string }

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
	return box, email.NewClient(email.Config{Host: host, Port: n, From: "informd@informd.test"})
}

func (m *mailbox) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	say := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
	var got Letter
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
				got.Data += lines.Text() + "\n"
			}
			m.mu.Lock()
			m.mail = append(m.mail, got)
			m.mu.Unlock()
			got = Letter{}
			say("250 ok")
		case command == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}
