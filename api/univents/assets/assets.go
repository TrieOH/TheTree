package assets

import (
	"embed"

	"github.com/TrieOH/ts/kit/email"
)

// WARNING: everything under assets/ is compiled into the binary via embed.
// Only put small text files here (email templates, JSON schemas, examples).
// Do NOT embed images, fonts, PDFs, or anything over a few KB.

//go:embed emails/*.html
var files embed.FS

// Emails renders the email templates, by file name.
var Emails = email.NewRenderer(files, "emails/*.html")

type RequestSignatureEmailData struct {
	SignatoryName string
	EventName     string
	EditionName   string
	Link          string
	ExpiresInDays int
}

type SignatureCreatedEmailData struct {
	SignatoryName string
	EventName     string
	EditionName   string
	RevokeLink    string
}

type CertGrantedEmailData struct {
	AttendeeName string
	EventName    string
	EditionName  string
	CertName     string
	CertLink     string
	VerifyLink   string
}

type BadgeEmittedEmailData struct {
	AttendeeName string
	EventName    string
	EditionName  string
	BadgeLink    string
}

type TicketGiftedEmailData struct {
	RecipientName  string
	RecipientEmail string
	EventName      string
	EditionName    string
	TicketTypeName string
	ClaimLink      string
}
