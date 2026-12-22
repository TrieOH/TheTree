package legal_documents

import (
	"IdentityX/errs"
	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/database"
)

func mapDraft(src sqlc.LegalDocumentDraft) models.LegalDraft {
	draft := models.LegalDraft{
		ProjectID:   src.ProjectID,
		Kind:        models.LegalDocumentKind(src.Kind),
		Change:      models.LegalChange(src.Change),
		Summary:     src.Summary,
		Content:     src.Content,
		EffectiveAt: src.EffectiveAt,
		UpdatedAt:   src.UpdatedAt,
		PublishAt:   src.PublishAt,
		ScheduledBy: src.ScheduledBy,
	}
	draft.Hash = draftHash(&draft)
	if src.PublishAt != nil {
		draft.PublishOn = new(src.PublishAt.In(models.Brasilia).Format(time.DateOnly))
	}
	return draft
}

func (repo *Repo) draft(row sqlc.LegalDocumentDraft, err error) (*models.LegalDraft, error) {
	if err != nil {
		return nil, repo.dbe(err, errs.ErrLegalDraftNotFound)
	}
	return new(mapDraft(row)), nil
}

func (repo *Repo) GetDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDraft, error) {
	return repo.draft(repo.db(ctx).GetLegalDraft(ctx, sqlc.GetLegalDraftParams{ProjectID: projectID, Kind: string(kind)}))
}

func (repo *Repo) GetDraftForUpdate(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (*models.LegalDraft, error) {
	return repo.draft(repo.db(ctx).GetLegalDraftForUpdate(ctx, sqlc.GetLegalDraftForUpdateParams{ProjectID: projectID, Kind: string(kind)}))
}

func (repo *Repo) SaveDraft(ctx context.Context, in models.SaveLegalDraftInput) (*models.LegalDraft, error) {
	summary := ""
	if in.Summary != nil {
		summary = strings.TrimSpace(*in.Summary)
	}
	return repo.draft(repo.db(ctx).SaveLegalDraft(ctx, sqlc.SaveLegalDraftParams{
		ProjectID:   in.ProjectID,
		Kind:        string(in.Kind),
		Change:      string(in.Change),
		Summary:     summary,
		Content:     in.Content,
		EffectiveAt: in.EffectiveAt,
	}))
}

func (repo *Repo) ScheduleDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind, publishAt *time.Time, by *uuid.UUID) (*models.LegalDraft, error) {
	return repo.draft(repo.db(ctx).SetLegalDraftSchedule(ctx, sqlc.SetLegalDraftScheduleParams{
		ProjectID:   projectID,
		Kind:        string(kind),
		PublishAt:   publishAt,
		ScheduledBy: by,
	}))
}

func (repo *Repo) DeleteDraft(ctx context.Context, projectID uuid.UUID, kind models.LegalDocumentKind) (bool, error) {
	n, err := repo.db(ctx).DeleteLegalDraft(ctx, sqlc.DeleteLegalDraftParams{ProjectID: projectID, Kind: string(kind)})
	return n > 0, repo.dbe(err)
}

func (repo *Repo) ListDueDrafts(ctx context.Context, until time.Time) ([]models.LegalDraft, error) {
	rows, err := repo.db(ctx).ListDueLegalDrafts(ctx, &until)
	return database.Many(rows, err, repo.dbe, mapDraft)
}
