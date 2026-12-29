// Package erasure erases one person from the forms of a place, when they ask
// for it. It doesn't wait 30 days and can't be undone.
package erasure

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/models"

	"github.com/TrieOH/ts/kit/backend/identityx"
	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/validator"
)

type Deps struct {
	DB       *db.DB
	Authz    *authz.Service
	Audit    *audit_log.Log
	Accounts identityx.Accounts
	People   *respondents.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ErasePersonFromOrganization(ctx context.Context, organizationID uuid.UUID, body models.ErasePersonInput) (*models.Erasure, error) {
	return o.erase(ctx, models.AtOrganization(organizationID), body)
}

func (o *Operations) ErasePersonFromNamespace(ctx context.Context, namespaceID uuid.UUID, body models.ErasePersonInput) (*models.Erasure, error) {
	return o.erase(ctx, models.AtNamespace(namespaceID), body)
}

func (o *Operations) ErasePersonFromGroup(ctx context.Context, groupID uuid.UUID, body models.ErasePersonInput) (*models.Erasure, error) {
	return o.erase(ctx, models.AtGroup(groupID), body)
}

func (o *Operations) ErasePersonFromForm(ctx context.Context, formID uuid.UUID, body models.ErasePersonInput) (*models.Erasure, error) {
	return o.erase(ctx, models.AtForm(formID), body)
}

func (o *Operations) erase(ctx context.Context, at models.Place, body models.ErasePersonInput) (*models.Erasure, error) {
	_, err := o.Authz.At(ctx, at, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	forms, err := o.DB.ListFormsInside(ctx, db.ListFormsInsideParams{OrganizationID: at.OrganizationID, NamespaceID: at.NamespaceID, GroupID: at.GroupID, FormID: at.FormID})
	if err != nil {
		return nil, err
	}
	names, err := o.names(ctx, forms, body)
	if err != nil {
		return nil, err
	}
	erased := &models.Erasure{}
	// Who it was isn't recorded: that would keep what they asked to erase.
	event := new(audit_log.At(at, audit_log.Event{Action: models.AuditPersonErased, Target: new(at.ID())}))
	err = o.Audit.Change(ctx, o.DB, event, func(ctx context.Context) error {
		err := o.eraseFrom(ctx, forms, names, erased)
		event.After = audit_log.Fields{"count": erased.Responses}
		return err
	})
	if err != nil {
		return nil, err
	}
	return erased, nil
}

// names are all the ways these forms know someone.
func (o *Operations) names(ctx context.Context, forms []uuid.UUID, body models.ErasePersonInput) ([]models.RespondentName, error) {
	if body.Kind != models.ErasableEmail {
		return []models.RespondentName{{Kind: string(body.Kind), ID: body.ID}}, nil
	}
	address, ok := body.Email()
	if !ok {
		return nil, &validator.Error{Fields: []fielderr.Field{{Field: "id", Message: "that isn't an email address"}}}
	}
	names, err := o.DB.ListPeopleByEmail(ctx, db.ListPeopleByEmailParams{FormIds: forms, Email: address})
	if err != nil {
		return nil, err
	}
	// An anonymous form doesn't have the address of an account's owner.
	actor, err := o.Accounts.GetByEmail(ctx, address)
	if err != nil && !errors.Is(err, identityx.ErrNoAccount) {
		return nil, err
	}
	if err == nil && identityx.VerifiedEmail(actor) != "" {
		names = append(names, models.RespondentName{Kind: string(models.RespondentAccount), ID: actor.ID.String()})
	}
	return names, nil
}

func (o *Operations) eraseFrom(ctx context.Context, forms []uuid.UUID, names []models.RespondentName, erased *models.Erasure) error {
	if len(forms) == 0 || len(names) == 0 {
		return nil
	}
	var people, users, links []string
	for _, name := range names {
		for _, form := range forms {
			people = append(people, o.People.Code(form, &models.Respondent{Kind: models.RespondentKind(name.Kind), ID: name.ID}))
		}
		switch models.RespondentKind(name.Kind) {
		case models.RespondentAppUser:
			users = append(users, name.ID)
		case models.RespondentInvited:
			links = append(links, name.ID)
		case models.RespondentAccount:
		}
	}
	// Corrections go with the responses. Their files are left to the job that
	// empties the storage, which runs every day.
	responses, err := o.DB.ErasePerson(ctx, db.ErasePersonParams{FormIds: forms, People: people})
	if err != nil {
		return err
	}
	unfinished, err := o.DB.EraseUnfinished(ctx, db.EraseUnfinishedParams{FormIds: forms, People: people})
	if err != nil {
		return err
	}
	erased.Responses, erased.Unfinished = len(responses), int(unfinished)
	ids := make([]string, len(responses))
	for i, id := range responses {
		ids[i] = id.String()
	}
	return errors.Join(
		o.DB.EraseDeliveries(ctx, ids),
		o.DB.EraseSessions(ctx, db.EraseSessionsParams{FormIds: forms, UserIds: slices.Concat([]string{}, users)}),
		o.DB.EraseLinks(ctx, db.EraseLinksParams{FormIds: forms, LinkIds: slices.Concat([]string{}, links)}),
	)
}
