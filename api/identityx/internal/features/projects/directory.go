package projects

import (
	"context"
	"strings"
	"unicode/utf8"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/httpcache"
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
func (o *Operations) ListListedProjects(ctx context.Context, in models.ListListedProjectsInput) (*models.ListedProjectList, error) {
	limit := defaultDirectoryPage
	if in.Limit != nil {
		limit = min(max(*in.Limit, 1), maxDirectoryPage)
	}
	q := ""
	if in.Q != nil {
		// Postgres takes neither a NUL nor broken UTF-8, and no text has them.
		q = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(*in.Q, ""), "\x00", ""))
	}
	if utf8.RuneCountInString(q) > maxDirectorySearch {
		return nil, errs.ErrDirectorySearchTooLong
	}
	// One more than asked says whether there is a next page.
	items, err := o.DB.ListListedProjects(ctx, sqlc.ListListedProjectsParams{Pattern: "%" + likeEscaper.Replace(q) + "%", Before: in.Cursor, Lim: limit + 1})
	if err != nil {
		return nil, err
	}
	out := &models.ListedProjectList{Items: items}
	if len(items) > limit {
		out.Items = items[:limit]
		out.NextCursor = &items[limit-1].ID
	}
	httpcache.Tag(ctx, cachetags.Directory)
	return out, nil
}

// GetListedProject is a project's public page. One that isn't listed answers
// as if it never existed.
func (o *Operations) GetListedProject(ctx context.Context, projectID uuid.UUID) (*models.ListedProjectPage, error) {
	page, err := o.DB.GetListedProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	// Publishing or withdrawing a document changes the links.
	httpcache.Tag(ctx, cachetags.Directory,
		cachetags.LegalDocument(&projectID, models.LegalTerms), cachetags.LegalDocument(&projectID, models.LegalPrivacyPolicy))
	return page, nil
}
