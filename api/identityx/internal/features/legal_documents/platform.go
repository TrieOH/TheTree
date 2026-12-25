package legal_documents

import (
	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/models"
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"

	"go.yaml.in/yaml/v3"
)

//go:embed documents/*.md
var embedded embed.FS

// PlatformDocument is one of the platform's own documents as the repo holds
// it: a Markdown file whose front matter says which version it is.
type PlatformDocument struct {
	Kind        models.LegalDocumentKind
	Version     models.LegalVersion
	Change      models.LegalChange
	Summary     string
	Draft       bool
	EffectiveAt time.Time // zero without an effective_date
	Content     string    // in Portuguese
	// Translations are its texts in other languages, by language.
	Translations []models.LegalText
}

type frontMatter struct {
	Version       string `yaml:"version"`
	Change        string `yaml:"change"`
	Summary       string `yaml:"summary"`
	Draft         *bool  `yaml:"draft"`
	EffectiveDate string `yaml:"effective_date"`
}

// EmbeddedDocuments reads the documents built into the binary: terms.md is
// the Portuguese text, and terms.en.md the same version in English.
func EmbeddedDocuments() ([]PlatformDocument, error) {
	docs := make([]PlatformDocument, 0, len(models.PlatformLegalDocuments))
	for _, kind := range models.PlatformLegalDocuments {
		raw, err := embedded.ReadFile("documents/" + string(kind) + ".md")
		if err != nil {
			return nil, err
		}
		doc, err := ParsePlatformDocument(kind, raw)
		if err != nil {
			return nil, err
		}
		for _, language := range models.LegalTranslations {
			raw, err = embedded.ReadFile("documents/" + string(kind) + "." + string(language) + ".md")
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			text, err := doc.translation(language, raw)
			if err != nil {
				return nil, err
			}
			doc.Translations = append(doc.Translations, *text)
		}
		docs = append(docs, *doc)
	}
	return docs, nil
}

// ParsePlatformDocument reads a document's front matter and text. Every
// field but effective_date is required, draft included: forgetting it must
// not publish anything.
func ParsePlatformDocument(kind models.LegalDocumentKind, raw []byte) (*PlatformDocument, error) {
	fail := func(problem string, cause error) (*PlatformDocument, error) {
		return nil, errors.Join(fmt.Errorf("%s.md: %s", kind, problem), cause)
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	rest, opened := bytes.CutPrefix(raw, []byte("---\n"))
	head, body, closed := bytes.Cut(rest, []byte("\n---\n"))
	if !opened || !closed {
		return fail("it must start with front matter between two --- lines", nil)
	}
	var meta frontMatter
	dec := yaml.NewDecoder(bytes.NewReader(head))
	dec.KnownFields(true)
	err := dec.Decode(&meta)
	if err != nil {
		return fail("the front matter can't be read", err)
	}

	doc := &PlatformDocument{
		Kind:    kind,
		Change:  models.LegalChange(meta.Change),
		Summary: strings.TrimSpace(meta.Summary),
		Content: strings.TrimSpace(string(body)),
	}
	doc.Version, err = models.ParseLegalVersion(meta.Version)
	if err != nil {
		return fail("version", err)
	}
	switch {
	case doc.Change != models.LegalMajor && doc.Change != models.LegalRevision:
		return fail("change must be major or revision", nil)
	case (doc.Change == models.LegalMajor) != (doc.Version.Revision == 0):
		return fail(fmt.Sprintf("version %s and change: %s disagree: a major ends in .0, a revision doesn't", doc.Version, doc.Change), nil)
	case doc.Summary == "":
		return fail("summary is missing", nil)
	case meta.Draft == nil:
		return fail("draft must be true or false", nil)
	case doc.Content == "":
		return fail("the text is empty", nil)
	}
	doc.Draft = *meta.Draft
	if meta.EffectiveDate != "" {
		if doc.Change != models.LegalMajor {
			return fail("only a major has an effective_date", nil)
		}
		doc.EffectiveAt, err = time.ParseInLocation(time.DateOnly, meta.EffectiveDate, models.Brasilia)
		if err != nil {
			return fail("effective_date must be a date like 2027-01-31", err)
		}
	}
	return doc, nil
}

// translation reads the document's text in another language. Its front matter
// says the same as the Portuguese one's, except for the summary: all of a
// version's languages are published together.
func (d PlatformDocument) translation(language models.LegalLanguage, raw []byte) (*models.LegalText, error) {
	other, err := ParsePlatformDocument(d.Kind, raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", language, err)
	}
	if other.Version != d.Version || other.Change != d.Change || other.Draft != d.Draft || !other.EffectiveAt.Equal(d.EffectiveAt) {
		return nil, fmt.Errorf("%s.%s.md: version, change, draft and effective_date must be those of %s.md", d.Kind, language, d.Kind)
	}
	return &models.LegalText{
		Language: language, Summary: other.Summary, Content: other.Content, ContentHash: contentHash(other.Content),
	}, nil
}

// sameText reports whether a published version has the document's texts, in
// the same languages.
func (d PlatformDocument) sameText(published *models.LegalDocument) bool {
	if contentHash(d.Content) != published.ContentHash || len(published.Languages) != len(d.Translations)+1 {
		return false
	}
	for _, text := range d.Translations {
		stored, ok := published.In(text.Language)
		if !ok || stored.ContentHash != text.ContentHash {
			return false
		}
	}
	return true
}

// SyncPlatformDocuments publishes the embedded documents that left draft and
// are newer than what is published, with the notices of a major. It runs at
// every boot, and any number of instances may run it at once.
func (o *Operations) SyncPlatformDocuments(ctx context.Context) error {
	docs, err := EmbeddedDocuments()
	if err != nil {
		return err
	}
	return o.SyncPlatformDocumentsWith(ctx, docs)
}

// SyncPlatformDocumentsWith is SyncPlatformDocuments over the given
// documents.
func (o *Operations) SyncPlatformDocumentsWith(ctx context.Context, docs []PlatformDocument) error {
	var purge []string
	for _, doc := range docs {
		published, err := o.syncPlatformDocument(ctx, doc)
		if err != nil {
			return fmt.Errorf("sync the platform's %s: %w", doc.Kind, err)
		}
		if published {
			purge = append(purge, cachetags.PlatformLegalDocument(doc.Kind))
		}
	}
	if len(purge) == 0 {
		return nil
	}
	o.purgeLater(ctx, purge...)
	return nil
}

// purgeLater purges the edge cache through a job, for a boot or a job, which
// have no response to carry the purge. If it can't be queued the edge serves
// the old version until its copy expires (a week, httpcache.SharedEdge);
// that isn't worth failing for.
func (o *Operations) purgeLater(ctx context.Context, tags ...string) {
	err := o.Jobs.Enqueue(ctx, jobs.New(cachetags.PurgeJob, cachetags.PurgeArgs{Tags: tags}))
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "could not purge the edge cache after publishing legal documents",
			slog.Any("tags", tags), telemetry.Err(err))
	}
}

func (o *Operations) syncPlatformDocument(ctx context.Context, doc PlatformDocument) (published bool, err error) {
	if doc.Draft {
		return false, nil
	}
	// Most boots find nothing to do, and need neither a transaction nor the
	// lock to know it.
	now, err := o.readVersions(ctx, doc.Kind, nil)
	if err != nil || !doc.follows(ctx, now) {
		return false, err
	}
	ctx = audit.AsSystem(ctx)
	var stored *models.LegalDocument
	err = o.DB.WithTx(ctx, func(ctx context.Context) error {
		// Another instance may have published it while this one waited.
		now, err := o.lockVersions(ctx, doc.Kind, nil)
		if err != nil || !doc.follows(ctx, now) {
			return err
		}
		stored, err = o.publish(ctx, doc.toPublish(ctx, now.current), now.current, publication{})
		if err != nil || stored.Change != models.LegalMajor {
			return err
		}
		_, err = o.announce(ctx, stored, nil, nil)
		return err
	})
	if err != nil || stored == nil {
		return false, err
	}
	if emailed(stored) {
		o.sendNotice(ctx, stored.ID, models.LegalAnnouncement)
	}
	return true, nil
}

// follows reports whether the document comes after everything published. An
// older one is an old release still running, which changes nothing.
func (d PlatformDocument) follows(ctx context.Context, now versions) bool {
	if now.latest == nil {
		return true
	}
	log := func(problem string) {
		telemetry.Log().ErrorContext(ctx, problem, slog.String("document", string(d.Kind)), slog.String("version", d.Version.String()))
	}
	order := d.Version.Compare(now.latest.Version)
	if order == 0 && !d.sameText(now.latest) {
		// The check on published.yml stops this before a release. People
		// accepted the published text, so it stays.
		log("a platform document's text differs from the published one of the same version; the published text stays")
	}
	if order > 0 && now.latest.WithdrawnAt != nil && d.Version.Major == now.latest.Version.Major {
		// Who accepted the withdrawn text would count as having accepted this
		// one.
		log("a platform document revises a withdrawn major, so it isn't published; give it a new major")
		return false
	}
	return order > 0
}

func (d PlatformDocument) toPublish(ctx context.Context, current *models.LegalDocument) models.LegalDocument {
	change := d.Change
	if current == nil || current.Version.Major != d.Version.Major {
		// The major itself never got published here (a skipped release), so
		// its first version is what people have to accept.
		change = models.LegalMajor
	}
	effectiveAt := d.EffectiveAt
	if earliest := time.Now().Add(NoticePeriod); !effectiveAt.IsZero() && effectiveAt.Before(earliest) {
		telemetry.Log().WarnContext(ctx, "a platform document's effective_date leaves less than the notice period; using the full period",
			slog.String("document", string(d.Kind)), slog.String("version", d.Version.String()))
		effectiveAt = earliest
	}
	return models.LegalDocument{
		Kind:        d.Kind,
		Version:     d.Version,
		Change:      change,
		Summary:     d.Summary,
		Content:     d.Content,
		Languages:   slices.Clone(d.Translations),
		EffectiveAt: effectiveAt,
	}
}
