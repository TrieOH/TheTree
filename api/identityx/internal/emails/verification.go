package emails

import (
	"bytes"
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"time"

	"IdentityX/assets"
	"IdentityX/models"
)

// SendVerificationEmailArgs is the background job payload of an email that
// tells a project's owner about its verification or its limit.
type SendVerificationEmailArgs struct {
	Notice  models.VerificationNotice `json:"notice"`
	ToEmail string                    `json:"to_email"`
	Project string                    `json:"project"`
	// Missing is what the project still needs to be verified.
	Missing []models.ProjectRequirement `json:"missing"`
	// GraceEndsAt is nil when the limit applies already.
	GraceEndsAt *time.Time `json:"grace_ends_at"`
	// Users is how many people the project has, up to the limit.
	Users   int    `json:"users"`
	AppName string `json:"app_name"`
}

func (SendVerificationEmailArgs) Kind() string { return "verification_email.send" }

// SendSupportEmailConfirmationArgs is the background job payload of the email
// with the link that confirms a project's support email.
type SendSupportEmailConfirmationArgs struct {
	ToEmail     string `json:"to_email"`
	Project     string `json:"project"`
	Token       string `json:"token"`
	BaseURL     string `json:"base_url"`
	ExpiryHours int    `json:"expiry_hours"`
	AppName     string `json:"app_name"`
}

func (SendSupportEmailConfirmationArgs) Kind() string { return "support_email_confirmation.send" }

// verificationData are the variables of the template, which escapes them.
type verificationData struct {
	Title   string
	Lines   []string
	Missing []string
	// ActionURL and Action are the button, for a confirmation.
	ActionURL string
	Action    string
	Footer    string
	AppName   string
}

// RenderVerification renders a notice to a project's owner.
func RenderVerification(args SendVerificationEmailArgs) (subject, body string, err error) {
	d := verificationData{AppName: args.AppName}
	if len(args.Missing) > 0 {
		d.Footer = "Once it has all of that, the limit is gone. Accounts that already exist are never affected: they can always sign in."
	}
	for _, m := range args.Missing {
		d.Missing = append(d.Missing, m.Name())
	}
	limit := fmt.Sprintf("A project that isn't verified can have up to %d users.", models.UserLimit)
	until := ""
	if args.GraceEndsAt != nil {
		until = args.GraceEndsAt.In(models.Brasilia).Format("2006-01-02 15:04") + " (Brasilia time)"
	}
	switch args.Notice {
	case models.NoticeGraceStarted:
		d.Title = "Verify your project " + args.Project
		d.Lines = []string{limit, args.Project + " takes any number until " + until + ", because it's older than this rule. After that, it takes no new accounts above the limit until it's verified."}
	case models.NoticeVerificationLost:
		d.Title = "Your project " + args.Project + " isn't verified any more"
		if until == "" {
			d.Lines = []string{"It lost something it was verified by. " + limit + " Above that, it takes no new accounts from now on."}
			break
		}
		d.Lines = []string{"It lost something it was verified by.", limit + " " + args.Project + " takes any number until " + until + ". After that, it takes no new accounts above the limit until it's verified again."}
	case models.NoticeGraceEnding:
		d.Title = "Your project " + args.Project + " will soon be limited"
		d.Lines = []string{limit, "From " + until + " on, " + args.Project + " takes no new accounts above that, unless it's verified by then."}
	case models.NoticeUserLimit:
		d.Title = "Your project " + args.Project + " is reaching its limit of users"
		if args.Users >= models.UserLimit {
			d.Title = "Your project " + args.Project + " takes no new accounts"
			d.Lines = []string{limit + " " + args.Project + " reached that, so nobody else can sign up until it's verified."}
			break
		}
		d.Lines = []string{fmt.Sprintf("%s %s has %d. At %d, nobody else can sign up until it's verified.", limit, args.Project, args.Users, models.UserLimit)}
	default:
		return "", "", fmt.Errorf("unknown verification notice: %s", args.Notice)
	}
	return render(d)
}

// SupportEmailConfirmationURL builds the link of the confirmation:
//
//	{baseURL}/confirm-support-email?token={token}
func SupportEmailConfirmationURL(baseURL, token string) string {
	return strings.TrimRight(baseURL, "/") + "/confirm-support-email?token=" + url.QueryEscape(token)
}

// RenderSupportEmailConfirmation renders the email with the link. Its text is
// the platform's own: whoever reads it may never have heard of the project.
func RenderSupportEmailConfirmation(args SendSupportEmailConfirmationArgs) (subject, body string, err error) {
	return render(verificationData{
		Title: "Confirm the support email of " + args.Project,
		Lines: []string{
			args.Project + " uses IdentityX for its accounts, and gave this address for its users to write to.",
			"If that's right, confirm it with the button below.",
		},
		Action:    "Confirm this address",
		ActionURL: SupportEmailConfirmationURL(args.BaseURL, args.Token),
		Footer:    fmt.Sprintf("The link works for %d hours. If you don't know this project, ignore this email and nothing happens.", args.ExpiryHours),
		AppName:   args.AppName,
	})
}

func render(d verificationData) (subject, body string, err error) {
	if d.AppName == "" {
		d.AppName = "IdentityX"
	}
	tpl, err := template.New("verification").Parse(assets.VerificationEmailBody())
	if err != nil {
		return "", "", fmt.Errorf("parse verification email template: %w", err)
	}
	var buf bytes.Buffer
	err = tpl.Execute(&buf, d)
	if err != nil {
		return "", "", fmt.Errorf("render verification email template: %w", err)
	}
	return d.Title, buf.String(), nil
}
