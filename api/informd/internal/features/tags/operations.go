// Package tags is the labels on forms and responses: what an app or a person filters by.
package tags

import (
	"context"
	"slices"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

type Deps struct {
	DB    *db.DB
	Authz *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListGroupTags(ctx context.Context, groupID uuid.UUID) ([]models.Tag, error) {
	_, err := o.Authz.Group(ctx, groupID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListTagsAt(ctx, db.ListTagsAtParams{GroupID: &groupID})
}

func (o *Operations) ListNamespaceTags(ctx context.Context, namespaceID uuid.UUID) ([]models.Tag, error) {
	_, err := o.Authz.Namespace(ctx, namespaceID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	return o.DB.ListTagsAt(ctx, db.ListTagsAtParams{NamespaceID: &namespaceID})
}

func (o *Operations) ListMyTags(ctx context.Context, caller *idx.Identity) ([]models.Tag, error) {
	return o.DB.ListTagsAt(ctx, db.ListTagsAtParams{OwnerID: &caller.Sub.ID})
}

// changeable is a tag the caller manages: their own, or that of a place they
// are an admin of.
func (o *Operations) changeable(ctx context.Context, tagID uuid.UUID) error {
	tag, err := o.DB.GetTag(ctx, tagID)
	if err != nil {
		return err
	}
	if tag.OwnerID != nil {
		caller, err := o.Authz.Caller(ctx)
		if err != nil {
			return err
		}
		if *tag.OwnerID != caller.ID {
			return errs.ErrTagNotFound
		}
		return nil
	}
	_, err = o.Authz.At(ctx, models.Place{NamespaceID: tag.NamespaceID, GroupID: tag.GroupID}, models.RoleAdmin)
	return err
}

func (o *Operations) RenameTag(ctx context.Context, tagID uuid.UUID, body models.RenameTagInput) (*models.Tag, error) {
	err := o.changeable(ctx, tagID)
	if err != nil {
		return nil, err
	}
	return o.DB.UpdateTagName(ctx, db.UpdateTagNameParams{ID: tagID, Name: body.Name})
}

func (o *Operations) DeleteTag(ctx context.Context, tagID uuid.UUID) error {
	err := o.changeable(ctx, tagID)
	if err != nil {
		return err
	}
	return o.DB.DeleteTag(ctx, tagID)
}

// Put gives a form these tags and no others, making the ones that aren't
// there yet. Call it in a transaction. The caller checked who may.
func Put(ctx context.Context, queries *db.DB, form *models.Form, refs []models.TagRef) ([]models.Tag, error) {
	err := queries.ClearFormTags(ctx, form.ID)
	if err != nil {
		return nil, err
	}
	tags, ids, err := Make(ctx, queries, form, refs)
	if err != nil {
		return nil, err
	}
	return tags, queries.AddFormTags(ctx, db.AddFormTagsParams{FormID: form.ID, TagIds: ids})
}

// PutOnResponse is Put for a response of the form.
func PutOnResponse(ctx context.Context, queries *db.DB, form *models.Form, responseID uuid.UUID, refs []models.TagRef) ([]models.Tag, error) {
	err := queries.ClearResponseTags(ctx, responseID)
	if err != nil {
		return nil, err
	}
	tags, ids, err := Make(ctx, queries, form, refs)
	if err != nil {
		return nil, err
	}
	return tags, queries.AddResponseTags(ctx, db.AddResponseTagsParams{ResponseID: responseID, TagIds: ids})
}

// Make finds the tags of a form's place, or makes them there. The same one
// asked for twice comes back once.
func Make(ctx context.Context, queries *db.DB, form *models.Form, refs []models.TagRef) ([]models.Tag, []uuid.UUID, error) {
	place := db.UpsertTagByNameParams{OwnerID: form.OwnerID, GroupID: form.GroupID}
	if form.GroupID == nil {
		place.NamespaceID = form.NamespaceID
	}
	tags, ids := make([]models.Tag, 0, len(refs)), make([]uuid.UUID, 0, len(refs))
	for _, ref := range refs {
		// Most of the time it's there already, and reading holds nobody back.
		tag, err := queries.FindTag(ctx, db.FindTagParams{
			OwnerID: place.OwnerID, NamespaceID: place.NamespaceID, GroupID: place.GroupID, ExternalID: ref.ExternalID, Name: ref.Name,
		})
		if err != nil {
			return nil, nil, err
		}
		switch {
		case tag != nil && (ref.Name == "" || ref.Name == tag.Name):
		case ref.ExternalID != nil:
			tag, err = queries.UpsertTagByExternalID(ctx, db.UpsertTagByExternalIDParams{
				OwnerID: place.OwnerID, NamespaceID: place.NamespaceID, GroupID: place.GroupID, ExternalID: *ref.ExternalID, Name: ref.Name,
			})
		default:
			place.Name = ref.Name
			tag, err = queries.UpsertTagByName(ctx, place)
		}
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(ids, tag.ID) {
			tags, ids = append(tags, *tag), append(ids, tag.ID)
		}
	}
	return tags, ids, nil
}

// Move gives the responses of a form that moved the same tags where it is now.
// Call it in the transaction that moves it.
func Move(ctx context.Context, queries *db.DB, moved *models.Form) error {
	before, err := queries.ListTagsOnFormResponses(ctx, moved.ID)
	if err != nil {
		return err
	}
	for _, tag := range before {
		_, ids, err := Make(ctx, queries, moved, Refs([]models.Tag{tag}))
		if err != nil {
			return err
		}
		err = queries.SwapResponseTag(ctx, db.SwapResponseTagParams{FormID: moved.ID, FromID: tag.ID, ToID: ids[0]})
		if err != nil {
			return err
		}
	}
	return nil
}

// Refs are tags as something else would ask for them.
func Refs(tags []models.Tag) []models.TagRef {
	refs := make([]models.TagRef, len(tags))
	for i, tag := range tags {
		refs[i] = models.TagRef{ExternalID: tag.ExternalID, Name: tag.Name}
	}
	return refs
}

// Of are the tags of some forms, by the form's ID.
func Of(ctx context.Context, queries *db.DB, formIDs ...uuid.UUID) (map[uuid.UUID][]models.Tag, error) {
	rows, err := queries.ListTagsOfForms(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]models.Tag, len(formIDs))
	for _, id := range formIDs {
		out[id] = []models.Tag{}
	}
	for _, row := range rows {
		out[row.FormID] = append(out[row.FormID], row.Tag)
	}
	return out, nil
}

// OfResponses are the tags of some responses, by the response's ID.
func OfResponses(ctx context.Context, queries *db.DB, ids ...uuid.UUID) (map[uuid.UUID][]models.Tag, error) {
	rows, err := queries.ListTagsOfResponses(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]models.Tag, len(ids))
	for _, id := range ids {
		out[id] = []models.Tag{}
	}
	for _, row := range rows {
		out[row.ResponseID] = append(out[row.ResponseID], row.Tag)
	}
	return out, nil
}
