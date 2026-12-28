// Package assets is what goes into the binary: the emails.
package assets

import (
	"embed"

	"github.com/TrieOH/ts/kit/email"
)

//go:embed emails/*.html
var files embed.FS

// Emails renders the email templates, by file name.
var Emails = email.NewRenderer(files, "emails/*.html")

// InvitationEmail is what invitation.html shows.
type InvitationEmail struct {
	Place string // like "the form Feedback"
	Role  string // like "an admin"
	Link  string
	Days  int
}
