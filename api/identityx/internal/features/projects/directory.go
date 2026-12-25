package projects

import (
	"context"
	"strings"
	"unicode/utf8"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
)

// The public directory. What it shows, and of which projects, is the view
// listed_projects: anything else about a project, its organization's
// visibility included, never reaches a query here, so neither an answer nor
// how long it takes can tell.

const (
	defaultDirectoryPage = 20
	maxDirectoryPage     = 100
	maxDirectorySearch   = 100
)

// likeEscaper keeps what a person searches for from being a pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ListListedProjects is one page of the directory, newest first.
func (o *Operations) ListListedProjects(ctx context.Context, q *string, cursor *uuid.UUID, limit *int) (*models.ListedProjectList, error) {
	size := defaultDirectoryPage
	if limit != nil {
		size = min(max(*limit, 1), maxDirectoryPage)
	}
	search := ""
	if q != nil {
		// Postgres takes neither a NUL nor broken UTF-8, and no text has them.
		search = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(*q, ""), "\x00", ""))
	}
	if utf8.RuneCountInString(search) > maxDirectorySearch {
		return nil, errs.ErrDirectorySearchTooLong
	}
	// One more than asked says whether there is a next page.
	items, err := o.DB.ListListedProjects(ctx, sqlc.ListListedProjectsParams{Pattern: "%" + likeEscaper.Replace(search) + "%", Before: cursor, Lim: size + 1})
	if err != nil {
		return nil, err
	}
	out := &models.ListedProjectList{Items: items}
	if len(items) > size {
		out.Items = items[:size]
		out.NextCursor = &items[size-1].ID
	}
	return out, nil
}

// GetListedProject is a project's public page. One that isn't listed answers
// as if it never existed.
func (o *Operations) GetListedProject(ctx context.Context, projectID uuid.UUID) (*models.ListedProjectPage, error) {
	return o.DB.GetListedProject(ctx, projectID)
}
