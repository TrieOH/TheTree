package legal_documents

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/gen/errs"
	"IdentityX/internal/features/audit_log"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/xslices"
)

// standing is where the actor stands with its scope's documents. Nothing is
// ever due from somebody exempt.
func (o *Operations) standing(ctx context.Context, actor *models.Actor) ([]models.LegalStanding, error) {
	if actor.Type != models.HumanActorType {
		return nil, nil
	}
	list, err := o.DB.ListLegalStatus(ctx, db.ListLegalStatusParams{ActorID: actor.ID, ProjectID: actor.ProjectID, Kinds: kindNames(models.UserLegalDocuments)})
	if err != nil || firstDue(list) == nil {
		return list, err
	}
	// Asked only here, so who is up to date costs one query.
	exempt, err := o.exempt(ctx, actor)
	if err != nil {
		return nil, err
	}
	if exempt {
		for i := range list {
			list[i].DueAt = nil
		}
	}
	return list, nil
}

func kindNames(kinds []models.LegalDocumentKind) []string {
	return xslices.MapSlice(kinds, func(k models.LegalDocumentKind) string { return string(k) })
}

func firstDue(list []models.LegalStanding) *time.Time {
	var due *time.Time
	for _, s := range list {
		if s.DueAt != nil && (due == nil || s.DueAt.Before(*due)) {
			due = s.DueAt
		}
	}
	return due
}

// AcceptanceDue is when the first version the actor hasn't accepted takes
// effect, possibly in the past, or nil when nothing is missing. Its tokens
// carry it, whether or not acceptance is Required, so turning that on
// reaches the tokens already out.
func (o *Operations) AcceptanceDue(ctx context.Context, actor *models.Actor) (*time.Time, error) {
	list, err := o.standing(ctx, actor)
	return firstDue(list), err
}

// CheckAccess answers LegalAcceptanceOverdueError when the actor still
// hasn't accepted a major in effect. The gate asks only for a token whose
// deadline passed, and nothing is read while acceptance isn't Required.
func (o *Operations) CheckAccess(ctx context.Context, actorID uuid.UUID) error {
	if !o.Required {
		return nil
	}
	actor, err := o.DB.GetActorByID(ctx, actorID)
	if err != nil {
		return err
	}
	list, err := o.standing(ctx, actor)
	if err != nil {
		return err
	}
	overdue := overdueDocuments(list, time.Now())
	if len(overdue) > 0 {
		return &errs.LegalAcceptanceOverdueError{Documents: overdue}
	}
	return nil
}

func overdueDocuments(list []models.LegalStanding, now time.Time) []string {
	var overdue []string
	for _, s := range list {
		if s.DueAt != nil && !now.Before(*s.DueAt) {
			overdue = append(overdue, string(s.Kind))
		}
	}
	return overdue
}

// GetMyLegalDocuments is where the signed-in human stands with each
// published document of their scope.
func (o *Operations) GetMyLegalDocuments(ctx context.Context, caller *models.Identity) (*models.MyLegalDocuments, error) {
	if caller.Sub.Type != models.HumanActorType {
		return nil, errs.ErrHumanOnly
	}
	actor, err := o.DB.GetActorByID(ctx, caller.Sub.ID)
	if err != nil {
		return nil, err
	}
	list, err := o.standing(ctx, actor)
	if err != nil {
		return nil, err
	}
	// The agreement never blocks the owner's own account, only their
	// projects.
	blocked := o.Required && len(overdueDocuments(list, time.Now())) > 0
	agreement, err := o.ownerStanding(ctx, actor)
	if err != nil {
		return nil, err
	}
	list = append(list, agreement...)
	out := &models.MyLegalDocuments{Blocked: blocked, Items: make([]models.LegalStatus, len(list))}
	for i, s := range list {
		out.Items[i] = models.LegalStatus{
			Kind:            s.Kind,
			CurrentVersion:  s.Current,
			EffectiveAt:     s.EffectiveAt,
			AcceptedVersion: s.Accepted(),
			NeedsAcceptance: s.DueAt != nil,
			Deadline:        s.DueAt,
		}
	}
	return out, nil
}

// ── stats and export ──────────────────────────────────────────────────────

// GetPlatformLegalStats counts who accepted each version of the platform's
// document, for platform admins.
func (o *Operations) GetPlatformLegalStats(ctx context.Context, kind models.LegalDocumentKind) (*models.LegalStats, error) {
	err := o.Authz.CheckPlatform(ctx, models.PlatformRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.stats(ctx, kind, nil)
}

// GetProjectLegalStats does the same for a project's document, for its owner
// and admins.
func (o *Operations) GetProjectLegalStats(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalStats, error) {
	err := o.Authz.CheckProject(ctx, projectID, models.ProjectRoleAdmin)
	if err != nil {
		return nil, err
	}
	return o.stats(ctx, kind, &projectID)
}

func (o *Operations) stats(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalStats, error) {
	err := checkKind(kind, projectID)
	if err != nil {
		return nil, err
	}
	active, list, err := o.countAcceptances(ctx, kind, projectID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].WithdrawnAt != nil {
			list[i].Pending = 0 // nobody has to accept it
		}
	}
	return &models.LegalStats{ActiveUsers: active, Versions: list}, nil
}

func (o *Operations) countAcceptances(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (int, []models.LegalVersionStats, error) {
	if kind == models.LegalProjectAgreement {
		owners, err := o.DB.CountProjectOwners(ctx)
		if err != nil {
			return 0, nil, err
		}
		list, err := o.DB.ListAgreementVersionStats(ctx)
		return owners, list, err
	}
	active, err := o.DB.CountActiveHumans(ctx, projectID)
	if err != nil {
		return 0, nil, err
	}
	list, err := o.DB.ListLegalVersionStats(ctx, db.ListLegalVersionStatsParams{Kind: kind, ProjectID: projectID})
	return active, list, err
}

// ExportPlatformLegalAcceptances is ListPlatformLegalAcceptances as CSV.
func (o *Operations) ExportPlatformLegalAcceptances(ctx context.Context, kind models.LegalDocumentKind) ([]byte, error) {
	list, err := o.ListPlatformLegalAcceptances(ctx, kind)
	if err != nil {
		return nil, err
	}
	return o.export(ctx, kind, nil, list)
}

// ExportProjectLegalAcceptances is ListProjectLegalAcceptances as CSV.
func (o *Operations) ExportProjectLegalAcceptances(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) ([]byte, error) {
	list, err := o.ListProjectLegalAcceptances(ctx, projectID, kind)
	if err != nil {
		return nil, err
	}
	return o.export(ctx, kind, &projectID, list)
}

func (o *Operations) export(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, list []models.LegalAcceptance) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	rows := make([][]string, 0, len(list)+1)
	rows = append(rows, []string{"acceptance_id", "user_id", "email", "document", "version", "language", "content_hash", "source", "accepted_at"})
	for _, a := range list {
		email := ""
		if a.ActorEmail != nil {
			email = spreadsheetText(*a.ActorEmail)
		}
		rows = append(rows, []string{
			a.ID.String(), a.ActorID.String(), email, string(a.Kind), a.Version.String(), string(a.Language), a.ContentHash,
			string(a.Source), a.AcceptedAt.UTC().Format(time.RFC3339),
		})
	}
	err := w.WriteAll(rows)
	if err != nil {
		return nil, err
	}
	// It takes everybody's email out of IdentityX, so it leaves a trace.
	o.Audit.Observe(ctx, audit_log.Event{
		Action: models.AuditLegalAcceptancesExported, ProjectID: projectID, After: audit_log.Fields{"kind": kind, "rows": len(list)},
	})
	return buf.Bytes(), nil
}

// spreadsheetText keeps a spreadsheet from running a value somebody typed as
// a formula.
func spreadsheetText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
