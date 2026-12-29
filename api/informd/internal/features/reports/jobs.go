package reports

import (
	"context"
	"errors"
	"strings"

	"Informd/assets"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.On("report.staff", o.TellStaff)}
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
