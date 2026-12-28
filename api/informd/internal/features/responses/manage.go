package responses

import (
	"context"
	"uuid"

	"Informd/gen/errs"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/tags"
	"Informd/models"
)

// received are responses with what only the form's people see.
func (o *Operations) received(ctx context.Context, responses ...models.Response) ([]models.ReceivedResponse, error) {
	ids := make([]uuid.UUID, len(responses))
	for i := range responses {
		ids[i] = responses[i].ID
	}
	of, err := tags.OfResponses(ctx, o.DB, ids...)
	if err != nil {
		return nil, err
	}
	out := make([]models.ReceivedResponse, len(responses))
	for i := range responses {
		out[i] = models.ReceivedResponse{Response: responses[i], Tags: of[responses[i].ID]}
	}
	return out, nil
}

// response is one of a form's, for whoever has a role there.
func (o *Operations) response(ctx context.Context, formID, responseID uuid.UUID, minRole models.Role) (*models.Response, error) {
	_, err := o.Authz.Form(ctx, formID, minRole)
	if err != nil {
		return nil, err
	}
	response, err := o.DB.GetResponse(ctx, responseID)
	if err != nil {
		return nil, err
	}
	if response.FormID != formID {
		return nil, errs.ErrResponseNotFound
	}
	return response, nil
}

func (o *Operations) SetResponseTags(ctx context.Context, formID, responseID uuid.UUID, body models.SetResponseTagsInput) (*models.ReceivedResponse, error) {
	response, err := o.response(ctx, formID, responseID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return nil, err
	}
	received := &models.ReceivedResponse{Response: *response}
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		received.Tags, err = tags.PutOnResponse(ctx, o.DB, form, responseID, body.Tags)
		return err
	})
	event := audit_log.Event{Action: models.AuditResponseTagged, FormID: &formID, Target: &responseID}
	if err != nil {
		o.Audit.FailedIf(ctx, err, event)
		return nil, err
	}
	o.Audit.Observe(ctx, event)
	return received, nil
}
