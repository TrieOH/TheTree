// Package assets is what goes into the binary: the emails.
package assets

import (
	"embed"
	"time"

	"github.com/TrieOH/ts/kit/email"
)

//go:embed emails/*.html
var files embed.FS

// Emails renders the email templates, by file name.
var Emails = email.NewRenderer(files, "emails/*.html")

// FormLinkEmail is what form_link.html shows.
type FormLinkEmail struct {
	Title     string
	Link      string
	ExpiresAt *time.Time
}

// ResponseCopyEmail is what response_copy.html shows.
type ResponseCopyEmail struct {
	Title   string
	Answers []CopiedAnswer
}

type CopiedAnswer struct{ Question, Answer string }

// NoticeEmail is what notice.html shows: one thing that happened, and one
// button.
type NoticeEmail struct{ Title, Text, Link, Button, Small string }

// InvitationEmail is what invitation.html shows.
type InvitationEmail struct {
	Place string // like "the form Feedback"
	Role  string // like "an admin"
	Link  string
	Days  int
}
