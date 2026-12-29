// Package files is the files people answer with: sending one, reading one, and
// deleting the ones nobody uses.
package files

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/internal/rules/authz"
	"Informd/internal/rules/respondents"
	"Informd/internal/storage"
	"Informd/models"

	"github.com/TrieOH/ts/kit/fielderr"
	"github.com/TrieOH/ts/kit/httpserver"
	"github.com/TrieOH/ts/kit/validator"
)

// maxFormSize is how much all the files of one form can take.
const maxFormSize = 5 << 30

type Deps struct {
	DB     *db.DB
	Authz  *authz.Service
	People *respondents.Service
	Bucket *storage.Bucket
	Limit  *respondents.Limit
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// UploadFile says where to send a file, before anything is answered.
func (o *Operations) UploadFile(ctx context.Context, formID uuid.UUID, body models.UploadFileInput) (*models.FileUpload, error) {
	if !o.People.Take(ctx, o.Limit, formID) {
		return nil, httpserver.ErrRateLimited
	}
	_, version, _, err := o.People.Answering(ctx, formID, body.Version)
	if err != nil {
		return nil, err
	}
	question := version.Definition.Questions()[body.QuestionID]
	if question == nil || question.Type != models.QuestionFile {
		return nil, &validator.Error{Fields: []fielderr.Field{{Field: "question_id", Message: "no file question of this version has this id"}}}
	}
	contentType, _, _ := strings.Cut(strings.ToLower(body.ContentType), ";")
	field, message := question.Files.Refuses(contentType, body.Size)
	if field != "" {
		return nil, &validator.Error{Fields: []fielderr.Field{{Field: field, Message: message}}}
	}
	used, err := o.DB.SizeOfFormFiles(ctx, &formID)
	if err != nil {
		return nil, err
	}
	if used+body.Size > maxFormSize {
		return nil, errs.ErrFormIsFull
	}

	id := uuid.New() // hard to guess: whoever answers with it says it's theirs
	key := "responses/" + formID.String() + "/" + id.String()
	address, headers, err := o.Bucket.UploadURL(ctx, key, contentType, body.Size)
	if err != nil {
		return nil, err
	}
	_, err = o.DB.CreateFile(ctx, db.CreateFileParams{
		ID: id, FormID: &formID, QuestionID: body.QuestionID, Key: key, Name: fileName(body.Name), ContentType: contentType, Size: body.Size,
	})
	if err != nil {
		return nil, err
	}
	return &models.FileUpload{FileID: id, URL: address, Headers: headers, ExpiresAt: time.Now().Add(storage.Lifetime)}, nil
}

// fileName is a name without the folders some browsers send.
func fileName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	return name[strings.LastIndexAny(name, `/\`)+1:]
}

func (o *Operations) DownloadFile(ctx context.Context, formID, fileID uuid.UUID) (*models.FileDownload, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, err
	}
	file, err := o.DB.GetFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file.FormID == nil || *file.FormID != formID || file.ResponseID == nil {
		return nil, errs.ErrFileNotFound
	}
	address, err := o.Bucket.DownloadURL(ctx, file.Key, file.Name)
	if err != nil {
		return nil, err
	}
	return &models.FileDownload{File: *file, URL: address, ExpiresAt: time.Now().Add(storage.Lifetime)}, nil
}

// Sent checks the files in someone's answers, and gives their IDs. Each has to
// be there, for that question, and not in another response.
func (o *Operations) Sent(ctx context.Context, formID uuid.UUID, responseID *uuid.UUID, way models.Way) ([]uuid.UUID, []fielderr.Field, error) {
	of := map[uuid.UUID]uuid.UUID{} // the question of each file
	var ids []uuid.UUID
	for id, answer := range way.Answers {
		if way.Asked[id].Type != models.QuestionFile {
			continue
		}
		var sent []uuid.UUID
		err := json.Unmarshal(answer, &sent)
		if err != nil {
			return nil, nil, err // the answers were checked before
		}
		for _, file := range sent {
			of[file] = id
		}
		ids = append(ids, sent...)
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}
	found, err := o.DB.ListFilesByIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	var problems []fielderr.Field
	bad := func(question uuid.UUID, message string) {
		problems = append(problems, fielderr.Field{Field: "answers." + question.String(), Message: message})
	}
	for _, id := range ids {
		i := slices.IndexFunc(found, func(f models.File) bool { return f.ID == id })
		if i < 0 || found[i].FormID == nil || *found[i].FormID != formID || found[i].QuestionID != of[id] ||
			found[i].ResponseID != nil && (responseID == nil || *found[i].ResponseID != *responseID) {
			bad(of[id], "one of the files wasn't uploaded for this question")
			continue
		}
		if found[i].ResponseID != nil {
			continue // it was checked when it was sent
		}
		size, err := o.Bucket.Size(ctx, found[i].Key)
		if err != nil {
			return nil, nil, err
		}
		if size != found[i].Size {
			bad(of[id], "one of the files didn't finish uploading")
		}
	}
	return ids, problems, nil
}

// DeleteUnused deletes uploads nobody sent, and what a deleted response or form
// left behind.
func (o *Operations) DeleteUnused(ctx context.Context) error {
	for {
		unused, err := o.DB.ListUnusedFiles(ctx)
		if err != nil || len(unused) == 0 {
			return err
		}
		for _, file := range unused {
			// The file first: a row without a file is deleted tomorrow, and a
			// file without a row would stay for ever.
			failed := o.Bucket.Delete(ctx, file.Key)
			if failed == nil {
				failed = o.DB.DeleteFile(ctx, file.ID)
			}
			err = errors.Join(err, failed)
		}
		if err != nil {
			return err // the job tries again
		}
	}
}
