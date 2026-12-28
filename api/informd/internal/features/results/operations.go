// Package results is what a form's responses say together: counts and totals
// for each question, and all of them as a file.
package results

import (
	"bytes"
	"context"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/features/audit_log"
	"Informd/internal/features/responses"
	"Informd/internal/features/tags"
	"Informd/internal/rules/authz"
	"Informd/models"
)

type Deps struct {
	DB        *db.DB
	Authz     *authz.Service
	Audit     *audit_log.Log
	Responses *responses.Operations
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// batch is how many responses are read at a time.
const batch = 1000

// read goes through the responses that match, the newest first.
func (o *Operations) read(ctx context.Context, formID uuid.UUID, f models.ResponseFilter, do func([]models.Response) error) error {
	for {
		page, err := o.Responses.Find(ctx, formID, f, batch)
		if err != nil {
			return err
		}
		err = do(page)
		if err != nil || len(page) < batch {
			return err
		}
		f.Cursor = &page[batch-1].ID
	}
}

// versions are all of a form's, the newest first, and by number.
func (o *Operations) versions(ctx context.Context, formID uuid.UUID) ([]models.FormVersion, map[int]*models.Definition, error) {
	_, err := o.Authz.Form(ctx, formID, models.RoleMember)
	if err != nil {
		return nil, nil, err
	}
	versions, err := o.DB.ListFormVersions(ctx, formID)
	if err != nil {
		return nil, nil, err
	}
	byNumber := make(map[int]*models.Definition, len(versions))
	for i := range versions {
		byNumber[versions[i].Number] = &versions[i].Definition
	}
	return versions, byNumber, nil
}

func (o *Operations) GetResults(ctx context.Context, formID uuid.UUID, f models.ResponseFilter) (*models.FormResults, error) {
	versions, answered, err := o.versions(ctx, formID)
	if err != nil {
		return nil, err
	}
	results := models.ResultsOf(versions)
	return results, o.read(ctx, formID, f, func(page []models.Response) error {
		for i := range page {
			results.Add(&page[i], answered[page[i].Version])
		}
		return nil
	})
}

// ExportResponses is the responses that match, as CSV.
func (o *Operations) ExportResponses(ctx context.Context, formID uuid.UUID, f models.ResponseFilter) (*bytes.Buffer, error) {
	versions, answered, err := o.versions(ctx, formID)
	if err != nil {
		return nil, err
	}
	questions, _ := models.Asked(versions)
	table, count := newTable(questions, hiddenFields(versions)), 0
	err = o.read(ctx, formID, f, func(page []models.Response) error {
		ids := make([]uuid.UUID, len(page))
		for i := range page {
			ids[i] = page[i].ID
		}
		tagged, err := tags.OfResponses(ctx, o.DB, ids...)
		if err != nil {
			return err
		}
		names, err := o.Responses.FileNames(ctx, ids...)
		if err != nil {
			return err
		}
		for i := range page {
			table.response(&page[i], answered[page[i].Version], tagged[page[i].ID], names)
		}
		count += len(page)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Whoever downloads people's answers takes them out of Informd.
	o.Audit.Observe(ctx, audit_log.Event{
		Action: models.AuditResponsesExported, FormID: &formID, Target: &formID, After: audit_log.Fields{"count": count},
	})
	return table.done(), nil
}

// hiddenFields are the keys any version had, the newest version's first.
func hiddenFields(versions []models.FormVersion) (keys []string) {
	seen := map[string]bool{}
	for i := range versions {
		for _, field := range versions[i].Definition.Hidden {
			if !seen[field.Key] {
				seen[field.Key] = true
				keys = append(keys, field.Key)
			}
		}
	}
	return keys
}
