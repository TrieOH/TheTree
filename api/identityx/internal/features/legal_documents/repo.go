package legal_documents

import (
	"IdentityX/errs"
	"cmp"
	"context"
	"time"
	"uuid"

	"IdentityX/internal/sqlc"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/database"
)

type Repo struct {
	q   *sqlc.Queries
	dbe database.ErrorHandler
	// projectErr is dbe for the queries about a project.
	projectErr database.ErrorHandler
}

var (
	_ ports.LegalRepo       = (*Repo)(nil)
	_ ports.LegalRetention  = (*Repo)(nil)
	_ ports.LegalDraftRepo  = (*Repo)(nil)
	_ ports.LegalNoticeRepo = (*Repo)(nil)
)

func NewRepo(q *sqlc.Queries) *Repo {
	return &Repo{
		q:          q,
		dbe:        database.NewErrorHandler(errs.ErrLegalDocumentNotFound),
		projectErr: database.NewErrorHandler(errs.ErrProjectNotFound),
	}
}

// db is the queries handle, on the context's transaction when it carries one.
func (repo *Repo) db(ctx context.Context) *sqlc.Queries { return database.Queries(ctx, repo.q) }

func mapDocument(src sqlc.LegalDocument) models.LegalDocument {
	return models.LegalDocument{
		ID:          src.ID,
		ProjectID:   src.ProjectID,
		Kind:        models.LegalDocumentKind(src.Kind),
		Version:     models.LegalVersion{Major: src.Major, Revision: src.Revision},
		Change:      models.LegalChange(src.Change),
		Summary:     src.Summary,
		ContentHash: src.ContentHash,
		EffectiveAt: src.EffectiveAt,
		PublishedAt: src.PublishedAt,
		WithdrawnAt: src.WithdrawnAt,
		Content:     src.Content,
		Languages: []models.LegalText{{
			Language: models.LegalPortuguese, Summary: src.Summary, Content: src.Content, ContentHash: src.ContentHash,
		}},
	}
}

func mapVersion(src sqlc.ListLegalDocumentVersionsRow) models.LegalDocumentVersion {
	return models.LegalDocumentVersion{
		ID:          src.ID,
		ProjectID:   src.ProjectID,
		Kind:        models.LegalDocumentKind(src.Kind),
		Version:     models.LegalVersion{Major: src.Major, Revision: src.Revision},
		Change:      models.LegalChange(src.Change),
		Summary:     src.Summary,
		ContentHash: src.ContentHash,
		EffectiveAt: src.EffectiveAt,
		PublishedAt: src.PublishedAt,
		WithdrawnAt: src.WithdrawnAt,
	}
}

func (repo *Repo) LockPublishing(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) error {
	return repo.dbe(repo.db(ctx).LockLegalPublishing(ctx, sqlc.LockLegalPublishingParams{
		Kind:      string(kind),
		ProjectID: projectID,
	}))
}

func (repo *Repo) GetCurrent(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error) {
	row, err := repo.db(ctx).GetCurrentLegalDocument(ctx, sqlc.GetCurrentLegalDocumentParams{
		Kind:      string(kind),
		ProjectID: projectID,
	})
	return database.One(row, err, repo.dbe, mapDocument)
}

func (repo *Repo) GetLatest(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) (*models.LegalDocument, error) {
	row, err := repo.db(ctx).GetLatestLegalDocument(ctx, sqlc.GetLatestLegalDocumentParams{
		Kind:      string(kind),
		ProjectID: projectID,
	})
	return database.One(row, err, repo.dbe, mapDocument)
}

func (repo *Repo) WithdrawMajor(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, major int) ([]uuid.UUID, error) {
	ids, err := repo.db(ctx).WithdrawLegalMajor(ctx, sqlc.WithdrawLegalMajorParams{Kind: string(kind), ProjectID: projectID, Major: major})
	return ids, repo.dbe(err)
}

func (repo *Repo) Standing(ctx context.Context, actorID uuid.UUID, projectID *uuid.UUID, kinds []models.LegalDocumentKind) ([]models.LegalStanding, error) {
	names := make([]string, len(kinds))
	for i, kind := range kinds {
		names[i] = string(kind)
	}
	rows, err := repo.db(ctx).ListLegalStatus(ctx, sqlc.ListLegalStatusParams{ActorID: actorID, ProjectID: projectID, Kinds: names})
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListLegalStatusRow) models.LegalStanding {
		out := models.LegalStanding{
			Kind:        models.LegalDocumentKind(src.Kind),
			Current:     models.LegalVersion{Major: src.Major, Revision: src.Revision},
			EffectiveAt: src.EffectiveAt,
			DueAt:       src.DueAt,
		}
		if src.AcceptedMajor != nil && src.AcceptedRevision != nil {
			out.AcceptedVersion = &models.LegalVersion{Major: *src.AcceptedMajor, Revision: *src.AcceptedRevision}
		}
		return out
	})
}

func (repo *Repo) CountActiveUsers(ctx context.Context, projectID *uuid.UUID) (int, error) {
	n, err := repo.db(ctx).CountActiveHumans(ctx, projectID)
	return n, repo.dbe(err)
}

func (repo *Repo) ListVersionStats(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalVersionStats, error) {
	rows, err := repo.db(ctx).ListLegalVersionStats(ctx, sqlc.ListLegalVersionStatsParams{Kind: string(kind), ProjectID: projectID})
	return database.Many(rows, err, repo.dbe, mapVersionStats)
}

func (repo *Repo) ProjectAgreement(ctx context.Context, projectID uuid.UUID) (*models.AgreementStanding, error) {
	row, err := repo.db(ctx).GetProjectAgreement(ctx, projectID)
	return database.One(row, err, repo.projectErr, func(src sqlc.GetProjectAgreementRow) models.AgreementStanding {
		return mapAgreement(sqlc.ListOwnerAgreementsRow(src))
	})
}

func (repo *Repo) OwnerAgreements(ctx context.Context, ownerID uuid.UUID) ([]models.AgreementStanding, error) {
	rows, err := repo.db(ctx).ListOwnerAgreements(ctx, &ownerID)
	return database.Many(rows, err, repo.dbe, mapAgreement)
}

func mapAgreement(src sqlc.ListOwnerAgreementsRow) models.AgreementStanding {
	out := models.AgreementStanding{
		ProjectID: src.ProjectID, Migrated: src.Migrated, Exempt: src.Exempt,
		SignedMajor: src.SignedMajor, AcceptedMajor: src.AcceptedMajor, DueAt: src.DueAt,
	}
	if src.OwnerID != nil {
		out.OwnerID = *src.OwnerID
	}
	return out
}

func (repo *Repo) CountProjectOwners(ctx context.Context) (int, error) {
	n, err := repo.db(ctx).CountProjectOwners(ctx)
	return n, repo.dbe(err)
}

func (repo *Repo) ListAgreementVersionStats(ctx context.Context) ([]models.LegalVersionStats, error) {
	rows, err := repo.db(ctx).ListAgreementVersionStats(ctx)
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListAgreementVersionStatsRow) models.LegalVersionStats {
		return mapVersionStats(sqlc.ListLegalVersionStatsRow(src))
	})
}

func mapVersionStats(src sqlc.ListLegalVersionStatsRow) models.LegalVersionStats {
	return models.LegalVersionStats{
		Version:     models.LegalVersion{Major: src.Major, Revision: src.Revision},
		Change:      models.LegalChange(src.Change),
		PublishedAt: src.PublishedAt,
		EffectiveAt: src.EffectiveAt,
		WithdrawnAt: src.WithdrawnAt,
		Accepted:    src.Accepted,
		Pending:     src.Pending,
	}
}

func (repo *Repo) GetVersion(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID, version models.LegalVersion) (*models.LegalDocument, error) {
	row, err := repo.db(ctx).GetLegalDocumentVersion(ctx, sqlc.GetLegalDocumentVersionParams{
		Kind:      string(kind),
		ProjectID: projectID,
		Major:     version.Major,
		Revision:  version.Revision,
	})
	return database.One(row, err, repo.dbe, mapDocument)
}

func (repo *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.LegalDocument, error) {
	row, err := repo.db(ctx).GetLegalDocumentByID(ctx, id)
	return database.One(row, err, repo.dbe, mapDocument)
}

func (repo *Repo) ListVersions(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalDocumentVersion, error) {
	rows, err := repo.db(ctx).ListLegalDocumentVersions(ctx, sqlc.ListLegalDocumentVersionsParams{
		Kind:      string(kind),
		ProjectID: projectID,
	})
	return database.Many(rows, err, repo.dbe, mapVersion)
}

func (repo *Repo) Publish(ctx context.Context, doc models.LegalDocument) (*models.LegalDocument, error) {
	row, err := repo.db(ctx).InsertLegalDocument(ctx, sqlc.InsertLegalDocumentParams{
		Kind:        string(doc.Kind),
		ProjectID:   doc.ProjectID,
		Major:       doc.Version.Major,
		Revision:    doc.Version.Revision,
		Change:      string(doc.Change),
		Summary:     doc.Summary,
		Content:     doc.Content,
		ContentHash: doc.ContentHash,
		EffectiveAt: doc.EffectiveAt,
	})
	published, err := database.One(row, err, repo.dbe, mapDocument)
	if err != nil {
		return nil, err
	}
	for _, text := range doc.Languages {
		if text.Language == models.LegalPortuguese {
			continue
		}
		err = repo.db(ctx).InsertLegalTranslation(ctx, sqlc.InsertLegalTranslationParams{
			DocumentID: published.ID, Language: string(text.Language), Summary: text.Summary, Content: text.Content, ContentHash: text.ContentHash,
		})
		if err != nil {
			return nil, repo.dbe(err)
		}
		published.Languages = append(published.Languages, text)
	}
	return published, nil
}

func (repo *Repo) AddTranslations(ctx context.Context, doc *models.LegalDocument) error {
	rows, err := repo.db(ctx).ListLegalTranslations(ctx, doc.ID)
	if err != nil {
		return repo.dbe(err)
	}
	for _, row := range rows {
		doc.Languages = append(doc.Languages, models.LegalText{
			Language: models.LegalLanguage(row.Language), Summary: row.Summary, Content: row.Content, ContentHash: row.ContentHash,
		})
	}
	return nil
}

func (repo *Repo) RecordAcceptance(ctx context.Context, acceptance models.NewLegalAcceptance) (bool, error) {
	n, err := repo.db(ctx).InsertLegalAcceptance(ctx, sqlc.InsertLegalAcceptanceParams{
		ActorID:     acceptance.ActorID,
		DocumentID:  acceptance.DocumentID,
		Language:    string(cmp.Or(acceptance.Language, models.LegalPortuguese)),
		ContentHash: acceptance.ContentHash,
		Source:      string(acceptance.Source),
		Ip:          acceptance.IP,
		UserAgent:   acceptance.UserAgent,
		EmailHash:   acceptance.EmailHash,
	})
	return n > 0, repo.dbe(err)
}

func (repo *Repo) GetAcceptance(ctx context.Context, actorID, documentID uuid.UUID) (*models.LegalAcceptance, error) {
	row, err := repo.db(ctx).GetLegalAcceptance(ctx, sqlc.GetLegalAcceptanceParams{ActorID: actorID, DocumentID: documentID})
	return database.One(row, err, repo.dbe, func(src sqlc.GetLegalAcceptanceRow) models.LegalAcceptance {
		return models.LegalAcceptance{
			ID:          src.ID,
			ActorID:     src.ActorID,
			ProjectID:   src.ProjectID,
			Kind:        models.LegalDocumentKind(src.Kind),
			Version:     models.LegalVersion{Major: src.Major, Revision: src.Revision},
			Language:    models.LegalLanguage(src.Language),
			ContentHash: src.ContentHash,
			Source:      models.LegalAcceptanceSource(src.Source),
			AcceptedAt:  src.AcceptedAt,
		}
	})
}

func (repo *Repo) HasAcceptedMajor(ctx context.Context, actorID uuid.UUID, kind models.LegalDocumentKind, projectID *uuid.UUID, major int) (bool, error) {
	accepted, err := repo.db(ctx).HasAcceptedLegalMajor(ctx, sqlc.HasAcceptedLegalMajorParams{
		ActorID:   actorID,
		Kind:      string(kind),
		ProjectID: projectID,
		Major:     major,
	})
	return accepted, repo.dbe(err)
}

func (repo *Repo) ListAcceptances(ctx context.Context, kind models.LegalDocumentKind, projectID *uuid.UUID) ([]models.LegalAcceptance, error) {
	rows, err := repo.db(ctx).ListLegalAcceptances(ctx, sqlc.ListLegalAcceptancesParams{Kind: string(kind), ProjectID: projectID})
	return database.Many(rows, err, repo.dbe, func(src sqlc.ListLegalAcceptancesRow) models.LegalAcceptance {
		return models.LegalAcceptance{
			ID:          src.ID,
			ActorID:     src.ActorID,
			ProjectID:   src.ProjectID,
			Kind:        models.LegalDocumentKind(src.Kind),
			Version:     models.LegalVersion{Major: src.Major, Revision: src.Revision},
			Language:    models.LegalLanguage(src.Language),
			ContentHash: src.ContentHash,
			Source:      models.LegalAcceptanceSource(src.Source),
			AcceptedAt:  src.AcceptedAt,
			ActorEmail:  src.ActorEmail,
		}
	})
}

func (repo *Repo) DisownAcceptances(ctx context.Context, actorID uuid.UUID) error {
	return repo.dbe(repo.db(ctx).DisownLegalAcceptances(ctx, actorID))
}

func (repo *Repo) ForgetClients(ctx context.Context, deletedBefore time.Time) (int64, error) {
	n, err := repo.db(ctx).ForgetLegalAcceptanceClients(ctx, &deletedBefore)
	return n, repo.dbe(err)
}

func (repo *Repo) DeleteExpired(ctx context.Context, deletedBefore time.Time) (int64, error) {
	n, err := repo.db(ctx).DeleteExpiredLegalAcceptances(ctx, &deletedBefore)
	return n, repo.dbe(err)
}
