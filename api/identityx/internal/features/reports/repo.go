package reports

import (
	"context"
	"errors"
	"time"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
	"github.com/jackc/pgx/v5"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
}

var _ ports.ReportRepo = (*Repo)(nil)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{q: q, dbe: database.NewErrorHandler(errs.ErrReportNotFound)}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapReport(src sqlc.GetProjectReportRow) models.Report {
	return models.Report{
		ID: src.ID, ProjectID: src.ProjectID, ProjectName: src.ProjectName, Website: src.Website,
		Reason: models.ReportReason(src.Reason), Details: src.Details, ContactEmail: src.ContactEmail,
		Status: models.ReportStatus(src.Status), Note: src.Note, HandledBy: src.HandledBy, HandledAt: src.HandledAt,
		CreatedAt: src.CreatedAt,
	}
}

// What a stranger's report goes through (FindProject, Create and
// NotifyPlatformAdmins) returns the driver's error as it is: none of it is
// about something they sent, so all of it is a 500.

func (repo *Repo) FindProject(ctx context.Context, domains []string) (*uuid.UUID, error) {
	id, err := repo.db(ctx).FindReportedProject(ctx, domains)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no such project is an answer here
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (repo *Repo) Create(ctx context.Context, r models.Report) (uuid.UUID, error) {
	return repo.db(ctx).CreateProjectReport(ctx, sqlc.CreateProjectReportParams{
		ProjectID: r.ProjectID, Website: r.Website, Reason: string(r.Reason), Details: r.Details, ContactEmail: r.ContactEmail,
	})
}

func (repo *Repo) Get(ctx context.Context, id uuid.UUID) (*models.Report, error) {
	row, err := repo.db(ctx).GetProjectReport(ctx, id)
	return database.One(row, err, repo.dbe, mapReport)
}

func (repo *Repo) List(ctx context.Context, in models.ListReportsInput, limit int) ([]models.Report, error) {
	rows, err := repo.db(ctx).ListProjectReports(ctx, sqlc.ListProjectReportsParams{
		Status: (*string)(in.Status), Reason: (*string)(in.Reason), ProjectID: in.ProjectID, Cursor: in.Cursor, Lim: limit,
	})
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListProjectReportsRow) models.Report {
		return mapReport(sqlc.GetProjectReportRow(src))
	})
}

func (repo *Repo) Handle(ctx context.Context, id uuid.UUID, status models.ReportStatus, note *string, by uuid.UUID) error {
	n, err := repo.db(ctx).HandleProjectReport(ctx, sqlc.HandleProjectReportParams{ID: id, Status: string(status), Note: note, HandledBy: &by})
	if err == nil && n == 0 {
		err = pgx.ErrNoRows
	}
	return repo.dbe(err)
}

func (repo *Repo) NotifyPlatformAdmins(ctx context.Context, n models.Notification) error {
	_, err := repo.db(ctx).NotifyPlatformAdmins(ctx, sqlc.NotifyPlatformAdminsParams{
		Kind: n.Kind, Category: string(n.Category), Payload: n.Payload, ReferenceID: *n.ReferenceID,
	})
	return err
}

// DeleteOld deletes the reports made before the time.
func (repo *Repo) DeleteOld(ctx context.Context, before time.Time) (int64, error) {
	n, err := repo.db(ctx).DeleteOldProjectReports(ctx, before)
	return n, repo.dbe(err)
}
