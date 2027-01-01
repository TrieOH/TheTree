package mailtest

import (
	"context"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/TrieOH/ts/kit/config"
)

// Inbox is the mail one test sent. Its fields are the SMTP settings to send
// with, without TLS.
type Inbox struct {
	Host     string
	Port     int
	Username string
	Password string

	server  *Mailpit
	line    *line
	cleaned int // how many of the oldest emails Clean left out
}

// Config is for a backend, to send its mail here as in production.
func (i *Inbox) Config() config.SMTP {
	return config.SMTP{Host: i.Host, Port: i.Port, Username: i.Username, Password: i.Password, From: "tests@people.test"}
}

// Email is one email, already decoded.
type Email struct {
	ID          string
	From        mail.Address
	To          []mail.Address
	Subject     string
	Text        string
	HTML        string
	Inline      []File // images the HTML shows
	Attachments []File
}

// File is a file inside of an email.
type File struct {
	FileName    string
	ContentID   string
	ContentType string
	Size        int
}

// All is every email, the oldest first.
func (i *Inbox) All(tb testing.TB) []Email {
	tb.Helper()
	ids := i.ids(tb)[i.cleaned:]
	emails := make([]Email, len(ids))
	for n, id := range ids {
		i.get(tb, "/api/v1/message/"+id, &emails[n])
	}
	return emails
}

// ids finds this inbox's mail, the oldest first: Mailpit tags each email with
// the username that sent it.
func (i *Inbox) ids(tb testing.TB) []string {
	tb.Helper()
	query := url.Values{"query": {`tag:"` + i.Username + `"`}, "limit": {"1000"}}
	var found struct{ Messages []struct{ ID string } }
	i.get(tb, "/api/v1/search?"+query.Encode(), &found)
	ids := make([]string, len(found.Messages))
	for n, message := range found.Messages {
		ids[len(ids)-1-n] = message.ID
	}
	return ids
}

// To is every email to an address, the oldest first.
func (i *Inbox) To(tb testing.TB, address string) []Email {
	tb.Helper()
	return slices.DeleteFunc(i.All(tb), func(e Email) bool { return !e.IsTo(address) })
}

// One is the only email. The test fails if there are more, or none.
func (i *Inbox) One(tb testing.TB) Email {
	tb.Helper()
	all := i.All(tb)
	if len(all) != 1 {
		tb.Fatalf("mailtest: %d emails, want 1: %q", len(all), subjects(all))
	}
	return all[0]
}

// Empty fails the test if anything was sent.
func (i *Inbox) Empty(tb testing.TB) {
	tb.Helper()
	all := i.All(tb)
	if len(all) > 0 {
		tb.Fatalf("mailtest: %d emails, want none: %q", len(all), subjects(all))
	}
}

// Clean forgets every email so far.
func (i *Inbox) Clean(tb testing.TB) {
	tb.Helper()
	i.cleaned = len(i.ids(tb))
}

func (i *Inbox) get(tb testing.TB, path string, answer any) {
	tb.Helper()
	err := i.server.get(context.Background(), path, answer)
	if err != nil {
		tb.Fatalf("mailtest: %v", err)
	}
}

// IsTo says if the email went to an address.
func (e Email) IsTo(address string) bool {
	return slices.ContainsFunc(e.To, func(to mail.Address) bool { return strings.EqualFold(to.Address, address) })
}

// Contains says if the subject or the body has some text.
func (e Email) Contains(text string) bool {
	return strings.Contains(e.Subject, text) || strings.Contains(e.Text, text) || strings.Contains(e.HTML, text)
}

var link = regexp.MustCompile(`https?://[^\s"'<>]+`)

// Links are the links in the body, in order.
func (e Email) Links() []string {
	return link.FindAllString(e.Text, -1)
}

func subjects(emails []Email) []string {
	out := make([]string, len(emails))
	for n, e := range emails {
		out[n] = e.Subject
	}
	return out
}
