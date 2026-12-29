package responses

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"uuid"

	"Informd/assets"
	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.On("response.copy", o.SendCopy)}
}

// queueCopy sends whoever answered a copy, if the form does that and their
// address is proven to be theirs: a typed one could be anybody's, and so could
// the one an app gives, which can send its own emails. The address
// goes with the job and is kept nowhere, for an anonymous form too.
func (o *Operations) queueCopy(ctx context.Context, form *models.Form, who *models.Respondent, response *models.Response) {
	if !form.Settings.EmailCopy || who == nil || who.Email == nil || who.Kind == models.RespondentAppUser {
		return
	}
	if !o.Copies.Take(ctx, form.ID) {
		telemetry.Log().WarnContext(ctx, "copy of a response not sent: the form sent too many", slog.String("form_id", form.ID.String()))
		return
	}
	err := o.Queue.ResponseCopy(ctx, models.ResponseCopy{ResponseID: response.ID, To: *who.Email})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "copy of a response not queued", telemetry.Err(err))
	}
}

// SendCopy emails someone what they answered.
func (o *Operations) SendCopy(ctx context.Context, args models.ResponseCopy) error {
	response, err := o.DB.GetResponse(ctx, args.ResponseID)
	if errors.Is(err, errs.ErrResponseNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	form, err := o.DB.GetFormByID(ctx, response.FormID)
	if err != nil {
		return err
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: response.FormID, Number: response.Version})
	if err != nil {
		return err
	}
	names, err := o.FileNames(ctx, response.ID)
	if err != nil {
		return err
	}
	title := strings.Join(strings.Fields(form.Title), " ") // on one line, for the subject
	content := assets.ResponseCopyEmail{Title: title}
	for _, page := range version.Definition.Pages {
		for i := range page.Questions {
			q := &page.Questions[i]
			if answer, ok := response.Answers[q.ID]; ok {
				content.Answers = append(content.Answers, assets.CopiedAnswer{Question: q.Title, Answer: q.Readable(answer, names)})
			}
		}
	}
	body, err := assets.Emails.Render("response_copy.html", content)
	if err != nil {
		return err
	}
	return o.Email.Send(ctx, email.Message{To: []string{args.To}, Subject: "Your answers to " + title, Body: body, HTML: true})
}

// FileNames are the names of the files of some responses.
func (o *Operations) FileNames(ctx context.Context, responseIDs ...uuid.UUID) (map[uuid.UUID]string, error) {
	files, err := o.DB.ListFilesOfResponses(ctx, responseIDs)
	if err != nil {
		return nil, err
	}
	names := make(map[uuid.UUID]string, len(files))
	for _, file := range files {
		names[file.ID] = file.Name
	}
	return names, nil
}
