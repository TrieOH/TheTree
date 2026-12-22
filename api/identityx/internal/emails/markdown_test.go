package emails

import (
	"strings"
	"testing"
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

func TestLegalNoticeEmail(t *testing.T) {
	doc := &models.LegalDocument{
		ID: uuid.New(), Kind: models.LegalPrivacyPolicy, Version: models.LegalVersion{Major: 2},
		Summary: "We <b>added</b> a partner.", Content: "# Policy\n\n<script>alert(1)</script>\n\nWe keep **little**.",
	}
	data, err := LegalData(SendLegalUpdateArgs{DocumentID: doc.ID, ProjectName: "Acme"}, doc)
	if err != nil {
		t.Fatal(err)
	}
	subject, body, err := Render(Default(models.TosEmailTemplateKind), data)
	if err != nil {
		t.Fatal(err)
	}
	if subject != "Changes to our Privacy Policy" {
		t.Errorf("subject = %q", subject)
	}
	for _, want := range []string{"<h1>Policy</h1>", "<strong>little</strong>", "Version 2.0", "We &lt;b&gt;added&lt;/b&gt; a partner."} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"<script>", "reach us through"} {
		if strings.Contains(body, bad) {
			t.Errorf("the notice of a project without a domain has %q", bad)
		}
	}
	if strings.Contains(body, "you agree to") {
		t.Error("the notice must not claim that using the service is agreeing")
	}
}
