package legal_documents

import (
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"IdentityX/models"

	"go.yaml.in/yaml/v3"
)

// publishedVersion is an entry of documents/published.yml.
type publishedVersion struct {
	Version string `yaml:"version"`
	Change  string `yaml:"change"`
	SHA256  string `yaml:"sha256"`
	// Translations are the hashes of the version's other languages.
	Translations map[models.LegalLanguage]string `yaml:"translations"`
}

// checkPublished is the check that stops a release whose text changed
// without a new version, or whose version and change disagree. history is
// the document's entries in published.yml, oldest first.
func checkPublished(doc PlatformDocument, history []publishedVersion) error {
	var last models.LegalVersion
	step := func(version models.LegalVersion, change models.LegalChange) error {
		if last == (models.LegalVersion{}) && change != models.LegalMajor {
			return fmt.Errorf("%s: the first version must be a major", version)
		}
		if want := last.Next(change); version != want {
			return fmt.Errorf("version %s is change: %s after %s, so it must be %s", version, change, last, want)
		}
		return nil
	}
	for i, entry := range history {
		version, err := models.ParseLegalVersion(entry.Version)
		if err != nil {
			return err
		}
		if version != doc.Version {
			err = step(version, models.LegalChange(entry.Change))
			if err != nil {
				return fmt.Errorf("published.yml: %w", err)
			}
			last = version
			continue
		}
		switch {
		case i != len(history)-1:
			return fmt.Errorf("version %s was followed by newer ones; a document only moves forward", version)
		case doc.Draft:
			return fmt.Errorf("version %s was published; a draft needs a new version", version)
		case entry.SHA256 != contentHash(doc.Content) || !maps.Equal(entry.Translations, translationHashes(doc)):
			return fmt.Errorf("the text of %s changed, or a language of it was added or removed, without a new version: people accepted the published text", version)
		case entry.Change != string(doc.Change):
			return fmt.Errorf("version %s was published as change: %s, not %s", version, entry.Change, doc.Change)
		}
		return step(version, doc.Change)
	}
	err := step(doc.Version, doc.Change)
	if err != nil || doc.Draft {
		return err
	}
	return fmt.Errorf("version %s leaves draft: add it to the end of %s in documents/published.yml:\n  - { version: %q, change: %s, sha256: %s%s }",
		doc.Version, doc.Kind, doc.Version, doc.Change, contentHash(doc.Content), translationsEntry(doc))
}

func translationHashes(doc PlatformDocument) map[models.LegalLanguage]string {
	hashes := make(map[models.LegalLanguage]string, len(doc.Translations))
	for _, text := range doc.Translations {
		hashes[text.Language] = contentHash(text.Content)
	}
	return hashes
}

func translationsEntry(doc PlatformDocument) string {
	hashes := make([]string, 0, len(doc.Translations))
	for _, text := range doc.Translations {
		hashes = append(hashes, string(text.Language)+": "+contentHash(text.Content))
	}
	if len(hashes) == 0 {
		return ""
	}
	return ", translations: { " + strings.Join(hashes, ", ") + " }"
}

// TestEmbeddedDocuments is the CI check on the platform's own documents.
func TestEmbeddedDocuments(t *testing.T) {
	docs, err := readDocuments(embedded)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("documents/published.yml")
	if err != nil {
		t.Fatal(err)
	}
	var history map[models.LegalDocumentKind][]publishedVersion
	err = yaml.Unmarshal(raw, &history)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		err := checkPublished(doc, history[doc.Kind])
		if err != nil {
			t.Errorf("%s: %v", doc.Kind, err)
		}
	}
}

// TestEmbeddedLanguages — only the project agreement has an English text, and
// every embedded document is published.
func TestEmbeddedLanguages(t *testing.T) {
	docs, err := readDocuments(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		if doc.Draft {
			t.Errorf("%s is still a draft", doc.Kind)
		}
		want := 0
		if doc.Kind == models.LegalProjectAgreement {
			want = 1
		}
		if len(doc.Translations) != want {
			t.Errorf("%s has %d translations, want %d", doc.Kind, len(doc.Translations), want)
		}
	}
}
