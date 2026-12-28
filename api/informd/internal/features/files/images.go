package files

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/storage"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
)

// UploadImage says where to send a picture for a form's draft.
func (o *Operations) UploadImage(ctx context.Context, formID uuid.UUID, body models.UploadImageInput) (*models.FileUpload, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleAdmin)
	if err != nil {
		return nil, err
	}
	id := uuid.New()
	key := "images/" + id.String()
	address, headers, err := o.Bucket.UploadURL(ctx, key, body.ContentType, body.Size)
	if err != nil {
		return nil, err
	}
	err = o.DB.CreateImage(ctx, db.CreateImageParams{ID: id, Key: key, ContentType: body.ContentType, Size: body.Size})
	if err != nil {
		return nil, err
	}
	return &models.FileUpload{FileID: id, URL: address, Headers: headers, ExpiresAt: time.Now().Add(storage.Lifetime)}, nil
}

// keys are where a definition's pictures are, by ID.
func (o *Operations) keys(ctx context.Context, d *models.Definition) (map[uuid.UUID]string, error) {
	images := d.Images()
	if len(images) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	ids := make([]uuid.UUID, 0, len(images))
	for _, image := range images {
		ids = append(ids, image.ID)
	}
	rows, err := o.DB.ListImagesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	keys := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		keys[row.ID] = row.Key
	}
	return keys, nil
}

// Show fills in where to load a definition's pictures from.
func (o *Operations) Show(ctx context.Context, d *models.Definition) error {
	keys, err := o.keys(ctx, d)
	if err != nil {
		return err
	}
	for _, image := range d.Images() {
		if key := keys[image.ID]; key != "" {
			image.URL, err = o.Bucket.ImageURL(ctx, key)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// Missing are the pictures of a definition that nobody uploaded.
func (o *Operations) Missing(ctx context.Context, d *models.Definition) ([]fielderr.Field, error) {
	keys, err := o.keys(ctx, d)
	if err != nil {
		return nil, err
	}
	var problems []fielderr.Field
	for at, image := range d.Images() {
		if keys[image.ID] == "" {
			problems = append(problems, fielderr.Field{Field: at + ".id", Message: "upload the image first"})
		}
	}
	slices.SortFunc(problems, func(a, b fielderr.Field) int { return strings.Compare(a.Field, b.Field) })
	return problems, nil
}

// DeleteUnusedImages deletes the pictures no form shows any more.
func (o *Operations) DeleteUnusedImages(ctx context.Context) error {
	unused, err := o.DB.ListUnusedImages(ctx)
	if err != nil {
		return err
	}
	for _, image := range unused {
		failed := o.Bucket.Delete(ctx, image.Key)
		if failed == nil {
			failed = o.DB.DeleteImage(ctx, image.ID)
		}
		err = errors.Join(err, failed)
	}
	return err
}
