package emails

import (
	"fmt"
	"net/url"
	"strings"

	"IdentityX/assets"
	"IdentityX/models"
)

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
func RenderEmailChange(args models.EmailChangeEmail) (subject, body string, err error) {
	appName := args.AppName
	if appName == "" {
		appName = "IdentityX"
	}
	expiryHours := args.ExpiryHours
	if expiryHours <= 0 {
		expiryHours = 24
	}

	tpl, subject := "email_change_new.html", "Verify your new email address on "+appName
	if args.Target == models.EmailChangeTargetOld {
		tpl, subject = "email_change_old.html", "Confirm your email change on "+appName
	}
	body, err = assets.Emails.Render(tpl, EmailChangeData{
		ActionURL:   EmailChangeURL(args.BaseDomain, args.Token),
		OldEmail:    args.OldEmail,
		NewEmail:    args.NewEmail,
		AppName:     appName,
		AppDomain:   DomainHost(args.BaseDomain),
		ExpiryHours: expiryHours,
	})
	if err != nil {
		return "", "", fmt.Errorf("render email change: %w", err)
	}
	return subject, body, nil
}
