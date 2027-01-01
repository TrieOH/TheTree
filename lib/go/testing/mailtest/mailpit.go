// Package mailtest is a mail server for tests: Mailpit, on boxd.
//
//	inbox := mailtest.Start(t).Inbox(t)
//	// send mail to inbox.Host and inbox.Port, as inbox.Username
//	mail := inbox.One(t)
//	mail.Links()
package mailtest

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/MintzyG/boxd"
)

const (
	smtpPort = "1025"
	apiPort  = "8025"
)

// Mailpit is a container that every test shares. It stays up for the next run.
type Mailpit struct{ *boxd.Container }

var shared = sync.OnceValues(func() (*Mailpit, error) { return start() })

// Start finds the container, or starts it. Options get a container of their
// own, like another image. Without Docker the test is skipped, except in CI.
func Start(tb testing.TB, options ...boxd.Option) *Mailpit {
	tb.Helper()
	if testing.Short() {
		tb.Skip("mailtest: skipped by -short")
	}
	run := shared
	if len(options) > 0 {
		run = func() (*Mailpit, error) { return start(options...) }
	}
	mailpit, err := run()
	if errors.Is(err, boxd.ErrNoDocker) && os.Getenv("CI") == "" {
		tb.Skip(err)
	}
	if err != nil {
		tb.Fatalf("mailtest: %v", err)
	}
	return mailpit
}

func start(options ...boxd.Option) (*Mailpit, error) {
	container, err := boxd.Start(context.Background(), append([]boxd.Option{
		boxd.WithImage("axllent/mailpit:v1.35.1"),
		boxd.WithPort(smtpPort),
		boxd.WithPort(apiPort),
		boxd.WithEnv("MP_SMTP_AUTH_ACCEPT_ANY", "true"),
		boxd.WithEnv("MP_SMTP_AUTH_ALLOW_INSECURE", "true"),
		boxd.WithEnv("MP_TAGS_USERNAME", "true"), // what keeps the inboxes apart
		// Nothing is ever deleted: when Mailpit deletes mail, it can lose the tag
		// of an email that arrives meanwhile.
		boxd.WithEnv("MP_MAX_MESSAGES", "0"),
		boxd.WithWait(answers{}),
		boxd.WithReuse(),
	}, options...)...)
	if err != nil {
		return nil, err
	}
	return &Mailpit{Container: container}, nil
}

// answers waits until Mailpit says it's ready.
type answers struct{}

func (answers) Wait(ctx context.Context, c *boxd.Container) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	mailpit := &Mailpit{Container: c}
	for {
		err := mailpit.get(ctx, "/readyz", nil)
		if err == nil || ctx.Err() != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// URL is where its web page is, to look at the mail in a browser.
func (m *Mailpit) URL() string { return "http://" + net.JoinHostPort(m.Host, m.Port(apiPort)) }

// Inbox makes an inbox only for this test: it has what is sent with its
// username, to any address.
func (m *Mailpit) Inbox(tb testing.TB) *Inbox {
	tb.Helper()
	line := newLine(tb, net.JoinHostPort(m.Host, m.Port(smtpPort)))
	address := line.listener.Addr().(*net.TCPAddr) //nolint:forcetypeassert // it listens on TCP
	return &Inbox{Host: address.IP.String(), Port: address.Port, Username: rand.Text(), Password: "any", server: m, line: line}
}

// get asks Mailpit's API, and reads the JSON into answer unless it's nil.
func (m *Mailpit) get(ctx context.Context, path string, answer any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL()+path, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", path, response.Status)
	}
	if answer == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(answer)
}
