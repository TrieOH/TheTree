package emails

import (
	"fmt"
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

func RenderInvitation(args SendInvitationEmailArgs) (subject, body string, err error) {
	appName := args.AppName
	if appName == "" {
		appName = "IdentityX"
	}
	expiryDays := args.ExpiryDays
	if expiryDays <= 0 {
		expiryDays = 7
	}

	tpl := "org_invite.html"
	if args.TargetKind == models.InvitationTargetKindProject {
		tpl = "project_invite.html"
	}
	subject = fmt.Sprintf("You've been invited to join %s on %s", args.TargetName, appName)
	body, err = assets.Emails.Render(tpl, InvitationData{
		ActionURL:     InvitationURL(args.AppURL, args.Token),
		TargetName:    args.TargetName,
		TargetKind:    string(args.TargetKind),
		Role:          string(args.Role),
		InviterHandle: args.InviterHandle,
		AppName:       appName,
		AppDomain:     DomainHost(args.AppURL),
		Email:         args.ToEmail,
		ExpiryDays:    expiryDays,
	})
	if err != nil {
		return "", "", fmt.Errorf("render invitation email: %w", err)
	}
	return subject, body, nil
}
