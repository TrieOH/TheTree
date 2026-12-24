package emails

import (
	"regexp"
	"time"

	"IdentityX/models"
)

// LegalScope is whose document a notice is about, as the reader knows it:
// the project, or the platform itself.
type LegalScope struct {
	Name   string
	Domain string // without a scheme; empty for a project without one
}

// LegalData are the variables of a legal document's notice. The recipient's
// Email is left to the caller.
func LegalData(scope LegalScope, doc *models.LegalDocument, purpose models.LegalNoticePurpose) (Data, error) {
	content, err := RenderMarkdown(doc.Content)
	if err != nil {
		return Data{}, err
	}
	return Data{
		ProjectName:   scope.Name,
		ProjectDomain: scope.Domain,
		DocumentName:  doc.Kind.Name(),
		TosVersion:    doc.Version.String(),
		ChangeSummary: doc.Summary,
		EffectiveDate: doc.EffectiveAt.In(models.Brasilia).Format(time.DateOnly),
		TosContent:    content,
		Reminder:      purpose == models.LegalReminder,

		ProjectAgreement: doc.Kind == models.LegalProjectAgreement,
	}, nil
}

var bodyTag = regexp.MustCompile(`(?i)<body[^>]*>`)

const testBanner = `<div style="padding:12px 16px; background-color:#b91c1c; color:#ffffff; font-family:Arial, Helvetica, sans-serif; font-size:14px; font-weight:bold; text-align:center;">` +
	`TEST: only you received this. Nothing was published and nobody has to accept anything.</div>`

// MarkAsTest makes a rendered email impossible to take for the real one,
// whatever template made it.
func MarkAsTest(subject, body string) (testSubject, testBody string) {
	at := bodyTag.FindStringIndex(body)
	if at == nil {
		return "[TEST] " + subject, testBanner + body
	}
	return "[TEST] " + subject, body[:at[1]] + testBanner + body[at[1]:]
}
