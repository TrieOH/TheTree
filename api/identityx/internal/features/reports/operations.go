// Package reports is the reports feature: what the public reports about a
// project, for IdentityX's admins (ADR-0033). A report never bans anything,
// and the project never learns of it. Build wires it.
package reports

import (
	"context"
	"encoding/json"
	"strings"
	"uuid"

	"IdentityX/errs"
	"IdentityX/internal/audit"
	"IdentityX/internal/authz"
	"IdentityX/internal/botcheck"
	"IdentityX/internal/clientinfo"
	"IdentityX/internal/domains"
	"IdentityX/internal/plaintext"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

type Deps struct {
	DB    *sqlc.DB
	Authz *authz.Service
	Audit *audit.Log
	// BotCheck is nil without a Turnstile secret.
	BotCheck *botcheck.Turnstile
	Tx       database.TxRunner
}

type Operations struct {
	Deps

	limit *limit
}

func New(d Deps) *Operations { return &Operations{Deps: d, limit: newLimit()} }

// ReportProject keeps a report and tells the platform's admins. Whether the
// project exists changes neither the answer nor the work done for it.
func (o *Operations) ReportProject(ctx context.Context, in models.ReportProjectInput) error {
	report := sqlc.CreateProjectReportParams{ID: uuid.NewV7(), ProjectID: in.ProjectID, Reason: in.Reason, ContactEmail: in.ContactEmail}
	if in.Details != nil {
		report.Details = plaintext.Clean(*in.Details)
	}
	if report.ContactEmail != nil && *report.ContactEmail == "" {
		report.ContactEmail = nil
	}
	if in.Website != nil && strings.TrimSpace(*in.Website) != "" {
		host, err := domains.Normalize(*in.Website)
		if err != nil {
			return err
		}
		report.Website = &host
	}
	if report.ProjectID == nil && report.Website == nil {
		return errs.ErrReportTargetRequired
	}
	// The scope is the platform's, where no server can name the user's address.
	if !o.limit.take(clientinfo.LimitKey(ctx, nil)) {
		return httpserver.ErrRateLimited
	}
	err := o.BotCheck.Check(ctx, in.BotCheckToken)
	if err != nil {
		return err
	}
	if report.ProjectID == nil {
		report.ProjectID, err = o.DB.FindReportedProject(ctx, withParents(*report.Website))
		if err != nil {
			return err
		}
	}
	return o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		err := o.DB.CreateProjectReport(ctx, report)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]any{"report_id": report.ID, "reason": report.Reason, "project_id": report.ProjectID, "website": report.Website})
		if err != nil {
			return err
		}
		_, err = o.DB.NotifyPlatformAdmins(ctx, sqlc.NotifyPlatformAdminsParams{
			Kind: models.NotificationProjectReported, Category: string(models.NotificationCategoryAction), Payload: payload, ReferenceID: report.ID,
		})
		if err != nil {
			return err
		}
		// As the system: the reporter's address isn't kept.
		return o.Audit.Record(audit.AsSystem(ctx), audit.Event{
			Action: models.AuditReportReceived, Target: &report.ID, After: audit.Fields{"reason": report.Reason},
		})
	})
}

// withParents is the host and every domain above it with two labels or more.
// Who verified example.com answers for shop.example.com too.
func withParents(host string) []string {
	out := []string{host}
	for {
		_, parent, ok := strings.Cut(host, ".")
		if !ok || !strings.Contains(parent, ".") {
			return out
		}
		out = append(out, parent)
		host = parent
	}
}

// ListReports is one page of the reports, newest first, for platform admins.
func (o *Operations) ListReports(ctx context.Context, in models.ListReportsInput) (*models.ReportList, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	if (in.Status != nil && !in.Status.Valid()) || (in.Reason != nil && !in.Reason.Valid()) {
		return nil, errs.ErrInvalidReportFilter
	}
	size := defaultPageSize
	if in.Limit != nil {
		size = min(max(*in.Limit, 1), maxPageSize)
	}
	// One more than asked says whether there is a next page.
	items, err := o.DB.ListProjectReports(ctx, sqlc.ListProjectReportsParams{
		Status:    (*string)(in.Status),
		Reason:    (*string)(in.Reason),
		ProjectID: in.ProjectID,
		Cursor:    in.Cursor,
		Lim:       size + 1,
	})
	if err != nil {
		return nil, err
	}
	out := &models.ReportList{Items: items}
	if len(items) > size {
		out.Items = items[:size]
		out.NextCursor = &items[size-1].ID
	}
	return out, nil
}

// GetReport is one report, for platform admins.
func (o *Operations) GetReport(ctx context.Context, reportID uuid.UUID) (*models.Report, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.DB.GetProjectReport(ctx, reportID)
}

// HandleReport sets where a report stands. A nil note stays as it was.
func (o *Operations) HandleReport(ctx context.Context, caller *models.Identity, reportID uuid.UUID, status models.ReportStatus, note *string) (*models.Report, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	if note != nil {
		note = new(plaintext.Clean(*note))
	}
	var after *models.Report
	err = o.Tx.WithinTx(ctx, func(ctx context.Context) error {
		before, err := o.DB.GetProjectReport(ctx, reportID)
		if err != nil {
			return err
		}
		err = o.DB.HandleProjectReport(ctx, sqlc.HandleProjectReportParams{ID: reportID, Status: status, Note: note, HandledBy: &caller.Sub.ID})
		if err != nil {
			return err
		}
		after, err = o.DB.GetProjectReport(ctx, reportID)
		if err != nil {
			return err
		}
		return o.Audit.Record(ctx, audit.Event{
			Action: models.AuditReportHandled, Target: &reportID,
			Before: audit.Fields{"status": before.Status, "note": before.Note},
			After:  audit.Fields{"status": after.Status, "note": after.Note},
		})
	})
	return after, err
}
