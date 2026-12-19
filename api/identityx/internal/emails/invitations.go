package emails

import (
	"bytes"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"IdentityX/assets"
	"IdentityX/models"
)

// SendInvitationEmailArgs is the background job payload for sending an
// organization or project membership invitation email. Platform-only:
// invitation links always point at APP_URL/invite?token=<rawToken>.
type SendInvitationEmailArgs struct {
	TargetKind    models.InvitationTargetKind `json:"target_kind"`
	TargetName    string                      `json:"target_name"`
	Role          models.InvitationRole       `json:"role"`
	ToEmail       string                      `json:"to_email"`
	Token         string                      `json:"token"`
	InviterHandle string                      `json:"inviter_handle,omitempty"`
	AppURL        string                      `json:"app_url"`
	AppName       string                      `json:"app_name"`
	ExpiryDays    int                         `json:"expiry_days"`
}

func (SendInvitationEmailArgs) Kind() string { return "invitation.send" }

// InvitationData holds the template variables for invitation emails.
type InvitationData struct {
	ActionURL     string
	TargetName    string
	TargetKind    string
	Role          string
	InviterHandle string
	AppName       string
	AppDomain     string
	Email         string
	ExpiryDays    int
}

// InvitationURL builds the platform link for an invitation email:
//
//	{appURL}/invite?token={rawToken}
func InvitationURL(appURL, rawToken string) string {
	return strings.TrimRight(appURL, "/") + "/invite?token=" + url.QueryEscape(rawToken)
}

// RenderInvitation renders the built-in platform invitation template for the
// given job args.
func RenderInvitation(args SendInvitationEmailArgs) (subject, body string, err error) {
	appName := args.AppName
	if appName == "" {
		appName = "IdentityX"
	}
	expiryDays := args.ExpiryDays
	if expiryDays <= 0 {
		expiryDays = 7
	}

	var rawBody string
	switch args.TargetKind {
	case models.InvitationTargetKindProject:
		rawBody = assets.ProjectInviteEmailBody()
		subject = fmt.Sprintf("You've been invited to join %s on %s", args.TargetName, appName)
	default:
		rawBody = assets.OrgInviteEmailBody()
		subject = fmt.Sprintf("You've been invited to join %s on %s", args.TargetName, appName)
	}

	data := InvitationData{
		ActionURL:     InvitationURL(args.AppURL, args.Token),
		TargetName:    args.TargetName,
		TargetKind:    string(args.TargetKind),
		Role:          string(args.Role),
		InviterHandle: args.InviterHandle,
		AppName:       appName,
		AppDomain:     DomainHost(args.AppURL),
		Email:         args.ToEmail,
		ExpiryDays:    expiryDays,
	}

	tpl, err := template.New("invitation").Parse(rawBody)
	if err != nil {
		return "", "", fmt.Errorf("parse invitation email template: %w", err)
	}
	var buf bytes.Buffer
	err = tpl.Execute(&buf, data)
	if err != nil {
		return "", "", fmt.Errorf("render invitation email template: %w", err)
	}
	return subject, buf.String(), nil
}
