package emails_test

import (
	"strings"
	"testing"
	"time"

	"IdentityX/internal/emails"
	"IdentityX/models"
)

func TestRenderVerification(t *testing.T) {
	ends := new(time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	missing := []models.ProjectRequirement{models.RequiresTerms, models.RequiresSupportEmail}
	for name, c := range map[string]struct {
		notice  models.VerificationNotice
		ends    *time.Time
		users   int
		subject string
		phrase  string
	}{
		"older project":  {models.NoticeGraceStarted, ends, 50, "Verify your project Acme & Sons", "2027-03-01 09:00 (Brasilia time)"},
		"lost":           {models.NoticeVerificationLost, ends, 50, "Your project Acme & Sons isn't verified any more", "2027-03-01 09:00 (Brasilia time)"},
		"lost, no grace": {models.NoticeVerificationLost, nil, 50, "Your project Acme & Sons isn't verified any more", "from now on"},
		"ending":         {models.NoticeGraceEnding, ends, 50, "Your project Acme & Sons will soon be limited", "2027-03-01 09:00 (Brasilia time)"},
		"filling up":     {models.NoticeUserLimit, nil, 41, "Your project Acme & Sons is reaching its limit of users", "has 41. At 50"},
		"full":           {models.NoticeUserLimit, nil, 50, "Your project Acme & Sons takes no new accounts", "nobody else can sign up"},
	} {
		subject, body, err := emails.RenderVerification(emails.SendVerificationEmailArgs{
			Notice: c.notice, Project: "Acme & Sons", Missing: missing, GraceEndsAt: c.ends, Users: c.users,
		})
		if err != nil || subject != c.subject {
			t.Errorf("%s: subject %q, %v", name, subject, err)
		}
		for _, phrase := range []string{c.phrase, "up to 50 users", "<li>published terms of service</li>", "<li>a confirmed support email</li>", "they can always sign in", "IdentityX"} {
			if !strings.Contains(body, phrase) {
				t.Errorf("%s: the body doesn't say %q", name, phrase)
			}
		}
	}
	_, _, err := emails.RenderVerification(emails.SendVerificationEmailArgs{Notice: "nothing"})
	if err == nil {
		t.Error("an unknown notice must fail")
	}
}

func TestRenderSupportEmailConfirmation(t *testing.T) {
	subject, body, err := emails.RenderSupportEmailConfirmation(emails.SendSupportEmailConfirmationArgs{
		Project: "<b>Acme</b>", Token: "a.b+c", BaseURL: "https://idx.test/", ExpiryHours: 48, AppName: "IdentityX",
	})
	if err != nil || subject != "Confirm the support email of <b>Acme</b>" {
		t.Fatalf("subject %q, %v", subject, err)
	}
	for _, phrase := range []string{`href="https://idx.test/confirm-support-email?token=a.b%2Bc"`, "&lt;b&gt;Acme&lt;/b&gt;", "48 hours", "ignore this email"} {
		if !strings.Contains(body, phrase) {
			t.Errorf("the body doesn't have %q", phrase)
		}
	}
	if strings.Contains(body, "<b>Acme") || strings.Contains(body, "It still needs") {
		t.Error("the project's name must show as text, and nothing is missing")
	}
}
