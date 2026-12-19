package emails

import (
	"bytes"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"IdentityX/assets"
)

// EmailChangeTarget distinguishes the two independent confirmation emails sent
// during a dual-confirmation email change.
type EmailChangeTarget string

const (
	EmailChangeTargetOld EmailChangeTarget = "old"
	EmailChangeTargetNew EmailChangeTarget = "new"
)

// SendEmailChangeArgs is the background job payload for one half of a
// dual-confirmation email change. Two jobs are enqueued per request: one to
// the current address (target="old") and one to the new address (target="new").
type SendEmailChangeArgs struct {
	Target      EmailChangeTarget `json:"target"`
	ToEmail     string            `json:"to_email"`
	OldEmail    string            `json:"old_email"`
	NewEmail    string            `json:"new_email"`
	Token       string            `json:"token"`
	BaseDomain  string            `json:"base_domain"`
	AppName     string            `json:"app_name"`
	ExpiryHours int               `json:"expiry_hours"`
}

func (SendEmailChangeArgs) Kind() string { return "email_change.send" }

// EmailChangeData holds the template variables for email-change confirmation emails.
type EmailChangeData struct {
	ActionURL   string
	OldEmail    string
	NewEmail    string
	AppName     string
	AppDomain   string
	ExpiryHours int
}

// EmailChangeURL builds the confirmation link for an email-change email:
//
//	{baseDomain}/confirm-email-change?token={rawToken}
func EmailChangeURL(baseDomain, rawToken string) string {
	return strings.TrimRight(baseDomain, "/") + "/confirm-email-change?token=" + url.QueryEscape(rawToken)
}

// RenderEmailChange renders the built-in template for either the old-email or
// new-email confirmation message.
func RenderEmailChange(args SendEmailChangeArgs) (subject, body string, err error) {
	appName := args.AppName
	if appName == "" {
		appName = "IdentityX"
	}
	expiryHours := args.ExpiryHours
	if expiryHours <= 0 {
		expiryHours = 24
	}

	var rawBody string
	switch args.Target {
	case EmailChangeTargetOld:
		rawBody = assets.EmailChangeOldBody()
		subject = "Confirm your email change on " + appName
	default:
		rawBody = assets.EmailChangeNewBody()
		subject = "Verify your new email address on " + appName
	}

	data := EmailChangeData{
		ActionURL:   EmailChangeURL(args.BaseDomain, args.Token),
		OldEmail:    args.OldEmail,
		NewEmail:    args.NewEmail,
		AppName:     appName,
		AppDomain:   DomainHost(args.BaseDomain),
		ExpiryHours: expiryHours,
	}

	tpl, err := template.New("email_change").Parse(rawBody)
	if err != nil {
		return "", "", fmt.Errorf("parse email change template: %w", err)
	}
	var buf bytes.Buffer
	err = tpl.Execute(&buf, data)
	if err != nil {
		return "", "", fmt.Errorf("render email change template: %w", err)
	}
	return subject, buf.String(), nil
}
