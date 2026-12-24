package emails

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"IdentityX/models"
)

func TestRenderMarkdown(t *testing.T) {
	got, err := RenderMarkdown("# Terms\n\nBe **nice**, see [the site](https://example.com).\n\n1. one\n2. two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h1>Terms</h1>", "<strong>nice</strong>", `<a href="https://example.com"`, "<li>one</li>", "<td>1</td>"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
}

// A project writes its own documents, so the text is untrusted.
func TestRenderMarkdownIsSafe(t *testing.T) {
	for _, src := range []string{
		"<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>",
		"[x](javascript:alert(1))",
		"[x](JaVaScRiPt:alert(1))",
		"[x](data:text/html;base64,PHNjcmlwdD4=)",
		"<javascript:alert(1)>",
		"![pixel](https://tracker.example/p.gif)",
		`<a href="https://ok.example" onclick="alert(1)">x</a>`,
		"<style>body{display:none}</style>",
		"<iframe src=https://evil.example></iframe>",
		"<form action=https://evil.example><input name=password></form>",
	} {
		got, err := RenderMarkdown(src)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(got))
		for _, bad := range []string{"<script", "<img", "<style", "<iframe", "<form", "<input", "href=\"javascript", "href=\"data", "onclick=", "onerror="} {
			if strings.Contains(lower, bad) {
				t.Errorf("%q rendered %s:\n%s", src, bad, got)
			}
		}
	}
}

func noticeDocument() *models.LegalDocument {
	return &models.LegalDocument{
		ID: uuid.New(), Kind: models.LegalPrivacyPolicy, Version: models.LegalVersion{Major: 2},
		// The evening of the 31st in Brasilia.
		EffectiveAt: time.Date(2027, 2, 1, 1, 0, 0, 0, time.UTC),
		Summary:     "We <b>added</b> a partner.", Content: "# Policy\n\n<script>alert(1)</script>\n\nWe keep **little**.",
	}
}

func renderNotice(t *testing.T, scope LegalScope, purpose models.LegalNoticePurpose) (subject, body string) {
	t.Helper()
	data, err := LegalData(scope, noticeDocument(), purpose)
	if err != nil {
		t.Fatal(err)
	}
	subject, body, err = Render(Default(models.TosEmailTemplateKind), data)
	if err != nil {
		t.Fatal(err)
	}
	return subject, body
}

func TestLegalNoticeEmail(t *testing.T) {

	subject, body := renderNotice(t, LegalScope{Name: "Acme"}, models.LegalAnnouncement)
	if subject != "Changes to our Privacy Policy" {
		t.Errorf("subject = %q", subject)
	}
	for _, want := range []string{"<h1>Policy</h1>", "<strong>little</strong>", "Version 2.0", "We &lt;b&gt;added&lt;/b&gt; a partner."} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	// What the reader has to know: until when, what happens after, and the
	// way out.
	for _, want := range []string{"takes effect on 2027-01-31", "Nothing counts as accepting it for you", "may block your account until you do", "download a copy of your data and delete your account"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"<script>", "sign in at"} {
		if strings.Contains(body, bad) {
			t.Errorf("the notice of a project without a domain has %q", bad)
		}
	}
	for _, bad := range []string{"you agree to", "continue to use", "continued use", "keep using"} {
		if strings.Contains(body, bad) {
			t.Errorf("the notice must not say that using the service is agreeing: %q", bad)
		}
	}
}

func TestLegalReminderAndTestEmail(t *testing.T) {
	subject, body := renderNotice(t, LegalScope{Name: "Acme", Domain: "acme.test"}, models.LegalReminder)
	if subject != "Please accept our Privacy Policy" || !strings.Contains(body, "You have not accepted") || !strings.Contains(body, "at acme.test") {
		t.Errorf("the reminder: %q\n%s", subject, body)
	}

	subject, body = MarkAsTest(subject, body)
	banner, start := strings.Index(body, "TEST: only you"), strings.Index(body, "<body")
	if subject != "[TEST] Please accept our Privacy Policy" || start < 0 || banner < start || banner > strings.Index(body, "<table") {
		t.Errorf("a test email must say so at its top: %q\n%s", subject, body)
	}
	_, plain := MarkAsTest("s", "no body tag")
	if !strings.HasPrefix(plain, "<div") || !strings.HasSuffix(plain, "no body tag") {
		t.Errorf("a template without a body tag: %q", plain)
	}
}
