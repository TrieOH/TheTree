package forms

import (
	"context"
	"net/url"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
)

// PrefillForm makes a link to the form's page with some answers in it. They
// are only a start: whoever opens it can change them.
func (o *Operations) PrefillForm(ctx context.Context, formID uuid.UUID, body models.PrefillInput) (*models.PrefilledLink, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	if form.Version == nil {
		return nil, errs.ErrVersionNotFound
	}
	version, err := o.DB.GetFormVersion(ctx, db.GetFormVersionParams{FormID: formID, Number: *form.Version})
	if err != nil {
		return nil, err
	}
	answers, problems := version.Definition.CheckGiven(body.Answers)
	if len(problems) > 0 {
		return nil, &validator.Error{Fields: problems}
	}
	query := url.Values{}
	questions := version.Definition.Questions()
	for id, answer := range answers {
		query.Set(questions[id].Key, string(answer))
	}
	for key, value := range version.Definition.HiddenValues(body.Hidden) {
		query.Set(key, value)
	}
	link := o.AppURL + "/f/" + formID.String()
	if len(query) > 0 {
		link += "?" + query.Encode()
	}
	return &models.PrefilledLink{URL: link}, nil
}
