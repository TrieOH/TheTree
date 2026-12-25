package emails_test

import (
	"strings"
	"testing"
	"time"

	"IdentityX/internal/emails"
)

func TestRenderModeration(t *testing.T) {
	deadline := new(time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	args := emails.SendModerationEmailArgs{
		Scope: "Acme & Sons", Reason: "Line one\n<a href=\"https://evil.example\">click</a>", Deadline: deadline,
		ContactEmail: "help@acme.example", AppName: "IdentityX",
	}
	for notice, c := range map[emails.ModerationNotice]struct {
		subject       string
		reason, reply bool
		phrase        string
	}{
		emails.AccountBanned:   {"Your Acme & Sons account was banned", true, true, "a copy of your data or its deletion"},
		emails.AccountUnbanned: {"Your Acme & Sons account is open again", false, false, "You can sign in again"},
		emails.ProjectBanned:   {"Your project Acme & Sons was banned", true, true, "Nothing was deleted"},
		emails.ProjectUnbanned: {"Your project Acme & Sons is open again", true, false, "sign in again"},
		emails.ProjectWarned:   {"A warning about your project Acme & Sons", true, true, "2027-03-01 09:00 (Brasilia time)"},
	} {
		t.Run(string(notice), func(t *testing.T) {
			args.Notice = notice
			subject, body, err := emails.RenderModeration(args)
			if err != nil || subject != c.subject {
				t.Fatalf("subject %q, %v", subject, err)
			}
			if !strings.Contains(body, c.phrase) {
				t.Errorf("the body doesn't say %q", c.phrase)
			}
			if strings.Contains(body, "<a href=\"https://evil") || strings.Contains(body, "Line one") != c.reason {
				t.Error("the reason must show as text, and only where there is one")
			}
			if strings.Contains(body, "help@acme.example") != c.reply {
				t.Errorf("an address to write to: want %v", c.reply)
			}
			if strings.Contains(body, "personal projects") {
				t.Error("only an account of the platform has personal projects")
			}
		})
	}
	args.Notice, args.Platform = emails.AccountBanned, true
	_, body, err := emails.RenderModeration(args)
	if err != nil || !strings.Contains(body, "Your personal projects are closed too") {
		t.Errorf("a banned owner has to hear of their projects: %v", err)
	}
	args.Notice = "nothing"
	_, _, err = emails.RenderModeration(args)
	if err == nil {
		t.Error("an unknown notice must fail")
	}
}
