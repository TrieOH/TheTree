package mailtest_test

import (
	"net"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"lib/testing/mailtest"
)

// send sends an email that has to arrive.
func send(t *testing.T, inbox *mailtest.Inbox, to []string, lines ...string) {
	t.Helper()
	err := trySend(inbox, to, lines...)
	if err != nil {
		t.Fatal(err)
	}
}

// trySend sends an email as a backend does, by SMTP and with a login.
func trySend(inbox *mailtest.Inbox, to []string, lines ...string) error {
	address := net.JoinHostPort(inbox.Host, strconv.Itoa(inbox.Port))
	auth := smtp.PlainAuth("", inbox.Username, inbox.Password, inbox.Host)
	message := append([]string{"From: Informd <informd@informd.test>", "To: " + strings.Join(to, ", ")}, lines...)
	return smtp.SendMail(address, auth, "informd@informd.test", to, []byte(strings.Join(message, "\r\n")))
}

func TestEachTestHasItsOwnInbox(t *testing.T) {
	for _, name := range []string{"a", "b", "c", "d"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			inbox := mailtest.Start(t).Inbox(t)
			inbox.Empty(t)
			send(t, inbox, []string{"staff@informd.test"}, "Subject: from "+name, "", "hi")
			if got := inbox.One(t).Subject; got != "from "+name {
				t.Errorf("it has the email %q", got)
			}
		})
	}
}

func TestAnEmailIsDecoded(t *testing.T) {
	inbox := mailtest.Start(t).Inbox(t)
	send(t, inbox, []string{"ana@people.test", "bob@people.test"},
		"Subject: =?UTF-8?q?Inscri=C3=A7=C3=A3o?=", "Content-Type: text/plain; charset=UTF-8", "",
		"Olá, Ana", ".a line that starts with a dot", "https://informd.test/f/1?key=a&b=2")
	email := inbox.One(t)
	if email.Subject != "Inscrição" || email.From.Address != "informd@informd.test" || email.From.Name != "Informd" {
		t.Errorf("subject %q from %q", email.Subject, email.From)
	}
	if !email.IsTo("ana@people.test") || !email.IsTo("Bob@people.test") || email.IsTo("eve@people.test") {
		t.Errorf("it went to %v", email.To)
	}
	if !email.Contains("Olá, Ana") || !email.Contains("\n.a line") || email.Contains("Adeus") {
		t.Errorf("text %q", email.Text)
	}
	if got := email.Links(); !slices.Equal(got, []string{"https://informd.test/f/1?key=a&b=2"}) {
		t.Errorf("links %q", got)
	}
}

func TestLinksOfAnEmailInHTML(t *testing.T) {
	inbox := mailtest.Start(t).Inbox(t)
	send(t, inbox, []string{"ana@people.test"}, "Subject: Reset", "Content-Type: text/html; charset=UTF-8", "",
		`<p>Hi, <a href="https://informd.test/reset?token=a&amp;b=2">choose a password</a></p>`)
	if got := inbox.One(t).Links(); !slices.Equal(got, []string{"https://informd.test/reset?token=a&b=2"}) {
		t.Errorf("links %q", got)
	}
}

func TestAllAndToAreInOrder(t *testing.T) {
	inbox := mailtest.Start(t).Inbox(t)
	for _, mail := range []struct{ to, subject string }{{"ana@people.test", "1"}, {"bob@people.test", "2"}, {"ana@people.test", "3"}} {
		send(t, inbox, []string{mail.to}, "Subject: "+mail.subject, "", "hi")
	}
	subjects := func(emails []mailtest.Email) (out []string) {
		for _, e := range emails {
			out = append(out, e.Subject)
		}
		return out
	}
	if got := subjects(inbox.All(t)); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Errorf("all are %q", got)
	}
	if got := subjects(inbox.To(t, "ana@people.test")); !slices.Equal(got, []string{"1", "3"}) {
		t.Errorf("Ana's are %q", got)
	}
	inbox.Clean(t)
	inbox.Empty(t)
	send(t, inbox, []string{"bob@people.test"}, "Subject: 4", "", "hi")
	if got := inbox.One(t).Subject; got != "4" {
		t.Errorf("after Clean it has %q, want 4", got)
	}
}

func TestDownIsOnlyForThisTest(t *testing.T) {
	inbox, others := mailtest.Start(t).Inbox(t), mailtest.Start(t).Inbox(t)
	to := []string{"ana@people.test"}
	send(t, inbox, to, "Subject: 1", "", "hi")

	inbox.Down()
	err := trySend(inbox, to, "Subject: 2", "", "hi")
	if err == nil {
		t.Error("an email was sent with the server down")
	}
	send(t, others, to, "Subject: 1", "", "hi")

	inbox.Up()
	send(t, inbox, to, "Subject: 3", "", "hi")
	if got := len(inbox.All(t)); got != 2 {
		t.Errorf("%d emails arrived, want the 2 sent while it was up", got)
	}
}
