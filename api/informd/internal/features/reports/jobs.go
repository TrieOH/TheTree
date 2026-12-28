package reports

import (
	"context"
	"errors"
	"strings"

	"Informd/assets"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.On("report.staff", o.TellStaff), jobs.On("report.blocked", o.TellOwner)}
}

// TellStaff emails Informd's staff about a report.
func (o *Operations) TellStaff(ctx context.Context, args models.FormReported) error {
	report, err := o.DB.GetReport(ctx, args.ReportID)
	if errors.Is(err, errs.ErrReportNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	text := "Reason: " + string(report.Reason) + "."
	if report.Details != nil {
		text += " They said: " + *report.Details
	}
	return o.send(ctx, o.StaffEmail, args.FormID.String(), assets.NoticeEmail{
		Title: "A form was reported", Text: text, Link: o.AppURL + "/f/" + args.FormID.String(), Button: "See the form",
		Small: "Form " + args.FormID.String() + ". More reports of it today won't send another email.",
	})
}

// TellOwner emails whoever made a form that it was blocked.
func (o *Operations) TellOwner(ctx context.Context, args models.FormBlocked) error {
	form, err := o.DB.GetFormByID(ctx, args.FormID)
	if errors.Is(err, errs.ErrFormNotFound) {
		return nil
	}
	if err != nil || form.BlockedReason == nil {
		return err
	}
	actor, err := o.Accounts.GetByID(ctx, form.CreatedBy)
	if errors.Is(err, identityx.ErrNoAccount) {
		return nil
	}
	if err != nil {
		return err
	}
	address := identityx.VerifiedEmail(actor)
	if address == "" {
		return nil
	}
	title := strings.Join(strings.Fields(form.Title), " ")
	return o.send(ctx, address, title, assets.NoticeEmail{
		Title: "Your form was blocked: " + title, Text: "Nobody can answer it for now. The reason: " + *form.BlockedReason,
		Link: o.AppURL + "/forms/" + form.ID.String(), Button: "See the form", Small: "If you think this is wrong, write to " + o.StaffEmail + ".",
	})
}

func (o *Operations) send(ctx context.Context, to, about string, notice assets.NoticeEmail) error {
	body, err := assets.Emails.Render("notice.html", notice)
	if err != nil {
		return err
	}
	subject := notice.Title
	if !strings.Contains(subject, about) {
		subject += " (" + about + ")"
	}
	return o.Email.Send(ctx, email.Message{To: []string{to}, Subject: subject, Body: body, HTML: true})
}
