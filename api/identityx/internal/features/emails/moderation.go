package emails

import (
	"fmt"

	"IdentityX/assets"
	"IdentityX/models"
)

// moderationData are the variables of the template. The template escapes
// them: Reason is what an admin typed.
type moderationData struct {
	Title    string
	Lines    []string
	Reason   string
	Deadline string
	Contact  string
	AppName  string
}

// RenderModeration renders the email. Its text is the platform's own: a
// project can't change what its users are told about a ban.
func RenderModeration(args models.ModerationEmail) (subject, body string, err error) {
	d := moderationData{AppName: args.AppName, Reason: args.Reason}
	if d.AppName == "" {
		d.AppName = "IdentityX"
	}
	switch args.Notice {
	case models.AccountBanned:
		d.Title = "Your " + args.Scope + " account was banned"
		d.Lines = []string{"You can't sign in to " + args.Scope + " any more, or make a new account there."}
		if args.Platform {
			d.Lines = append(d.Lines, "Your personal projects are closed too: nobody can sign in to them. The projects of your organizations go on.")
		}
		d.Lines = append(d.Lines, "Your data wasn't deleted.")
		d.Contact = "To answer this, or to ask for a copy of your data or its deletion, write to " + args.ContactEmail + "."
	case models.AccountUnbanned:
		d.Title = "Your " + args.Scope + " account is open again"
		d.Lines = []string{"The ban of your " + args.Scope + " account was lifted. You can sign in again."}
		d.Reason = ""
	case models.ProjectBanned:
		d.Title = "Your project " + args.Scope + " was banned"
		d.Lines = []string{
			"Nobody can sign in or sign up to " + args.Scope + ", its API keys stopped working, and it isn't listed any more.",
			"Nothing was deleted. Its users can still download their data and close their accounts.",
		}
		d.Contact = "To answer this, write to " + args.ContactEmail + "."
	case models.ProjectUnbanned:
		d.Title = "Your project " + args.Scope + " is open again"
		d.Lines = []string{"The ban of " + args.Scope + " was lifted. Its users have to sign in again."}
	case models.ProjectWarned:
		d.Title = "A warning about your project " + args.Scope
		d.Lines = []string{"We looked at " + args.Scope + ", and something has to change. Otherwise we may ban the project."}
		if args.Deadline != nil {
			d.Deadline = args.Deadline.In(models.Brasilia).Format("2006-01-02 15:04") + " (Brasilia time)"
		}
		d.Contact = "To answer this, write to " + args.ContactEmail + "."
	default:
		return "", "", fmt.Errorf("unknown moderation notice: %s", args.Notice)
	}
	body, err = assets.Emails.Render("moderation.html", d)
	if err != nil {
		return "", "", fmt.Errorf("render moderation email: %w", err)
	}
	return d.Title, body, nil
}
