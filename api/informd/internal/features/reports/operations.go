// Package reports is what people say about bad forms, and how Informd's staff
// blocks one.
package reports

import (
	"context"
	"slices"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/gen/errs"
	"Informd/gen/jobs"
	"Informd/internal/features/audit_log"
	"Informd/internal/rules/respondents"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/httpserver"
)

type Deps struct {
	DB     *db.DB
	Audit  *audit_log.Log
	Queue  *jobs.Queue
	Email  email.Sender
	Limit  *respondents.Limit
	AppURL string
	// Staff are the accounts that can block forms, and StaffEmail is who hears
	// of a report.
	Staff      []uuid.UUID
	StaffEmail string
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// ReportForm keeps a report. It never blocks anything by itself.
func (o *Operations) ReportForm(ctx context.Context, formID uuid.UUID, body models.ReportFormInput) error {
	if !o.Limit.Take(ctx, formID) {
		return httpserver.ErrRateLimited
	}
	form, err := o.DB.GetFormByID(ctx, formID)
	if err != nil {
		return err
	}
	if form.Version == nil || form.DeletedAt != nil {
		return errs.ErrFormNotFound // nobody outside sees it
	}
	return o.DB.WithTx(ctx, func(ctx context.Context) error {
		today, err := o.DB.CountReportsToday(ctx, formID)
		if err != nil {
			return err
		}
		report, err := o.DB.CreateReport(ctx, db.CreateReportParams{FormID: formID, Reason: body.Reason, Details: body.Details, Email: (*string)(body.Email)})
		if err != nil || today > 0 {
			return err // one email a day for each form: the others are in the list
		}
		return o.Queue.ReportStaff(ctx, models.FormReported{ReportID: report.ID, FormID: formID})
	})
}

// staff refuses everyone who isn't Informd's staff.
func (o *Operations) staff(caller *idx.Identity) error {
	if !slices.Contains(o.Staff, caller.Sub.ID) {
		return errs.ErrNotStaff
	}
	return nil
}

func (o *Operations) ListReports(ctx context.Context, caller *idx.Identity, formID, cursor *uuid.UUID, limit *int) (*models.ReportPage, error) {
	err := o.staff(caller)
	if err != nil {
		return nil, err
	}
	return models.NewPage(limit, func(r *models.Report) uuid.UUID { return r.ID }, func(limit int) ([]models.Report, error) {
		return o.DB.ListReports(ctx, db.ListReportsParams{FormID: formID, Cursor: cursor, MaxRows: limit})
	})
}

func (o *Operations) BlockForm(ctx context.Context, caller *idx.Identity, formID uuid.UUID, body models.BlockFormInput) error {
	return o.setBlock(ctx, caller, formID, models.AuditFormBlocked, &body.Reason)
}

func (o *Operations) UnblockForm(ctx context.Context, caller *idx.Identity, formID uuid.UUID) error {
	return o.setBlock(ctx, caller, formID, models.AuditFormUnblocked, nil)
}

func (o *Operations) setBlock(ctx context.Context, caller *idx.Identity, formID uuid.UUID, action models.AuditAction, reason *string) error {
	err := o.staff(caller)
	if err != nil {
		return err
	}
	event := audit_log.Event{Action: action, FormID: &formID, Target: &formID}
	return o.Audit.Change(ctx, o.DB, &event, func(ctx context.Context) error {
		form, err := o.DB.SetFormBlock(ctx, db.SetFormBlockParams{ID: formID, Reason: reason})
		if err != nil || reason == nil {
			return err
		}
		return o.Queue.NotificationPlace(ctx, models.PlaceNotice{Place: models.AtForm(formID),
			Kind: models.NotificationFormBlocked, ReferenceID: formID, Occasion: form.BlockedAt.UTC().Format(time.DateTime),
			Details: models.NotificationDetails{Name: form.Title, Reason: *reason}})
	})
}
