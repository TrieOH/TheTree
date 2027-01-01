package mailtest

import (
	"io"
	"net"
	"sync/atomic"
	"testing"
)

// line is how one inbox reaches Mailpit, which every test shares: cutting it is
// that test's mail server going down, and nobody else's.
type line struct {
	listener net.Listener
	mailpit  string
	down     atomic.Bool
}

func newLine(tb testing.TB, mailpit string) *line {
	tb.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // it closes with the test
	if err != nil {
		tb.Fatalf("mailtest: %v", err)
	}
	l := &line{listener: listener, mailpit: mailpit}
	tb.Cleanup(func() { _ = listener.Close() })
	go l.serve()
	return l
}

func (l *line) serve() {
	for {
		from, err := l.listener.Accept()
		if err != nil {
			return // the test ended
		}
		go l.carry(from)
	}
}

func (l *line) carry(from net.Conn) {
	defer func() { _ = from.Close() }()
	if l.down.Load() {
		return
	}
	to, err := net.Dial("tcp", l.mailpit) //nolint:noctx // it closes with the connection
	if err != nil {
		return
	}
	defer func() { _ = to.Close() }()
	go func() { _, _ = io.Copy(to, from) }()
	_, _ = io.Copy(from, to)
}

// Down makes the mail server stop answering, until Up. What it already has
// stays.
func (i *Inbox) Down() { i.line.down.Store(true) }

// Up makes it answer again.
func (i *Inbox) Up() { i.line.down.Store(false) }
