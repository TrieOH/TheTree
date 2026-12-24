package legal_documents

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"IdentityX/models"

	"go.yaml.in/yaml/v3"
)

func platformFile(version, change, draft, body string) []byte {
	return fmt.Appendf(nil, "---\nversion: %q\nchange: %s\nsummary: What changed.\ndraft: %s\n---\n\n%s\n", version, change, draft, body)
}

func parsed(t *testing.T, raw []byte) PlatformDocument {
	t.Helper()
	doc, err := ParsePlatformDocument(models.LegalTerms, raw)
	if err != nil {
		t.Fatal(err)
	}
	return *doc
}

func TestParsePlatformDocument(t *testing.T) {
	doc := parsed(t, []byte("---\nversion: \"2.0\"\nchange: major\nsummary: New rules.\ndraft: false\neffective_date: 2027-03-01\n---\n\n# Terms\n\n---\n\nA rule above.\n"))
	if doc.Version.String() != "2.0" || doc.Change != models.LegalMajor || doc.Draft || doc.Summary != "New rules." ||
		doc.EffectiveAt.Format("2006-01-02") != "2027-03-01" || doc.Content != "# Terms\n\n---\n\nA rule above." {
		t.Fatalf("got %+v", doc)
	}

	valid := string(platformFile("1.0", "major", "true", "Text"))
	for name, raw := range map[string]string{
		"no front matter":            "# Terms",
		"unclosed front matter":      "---\nversion: \"1.0\"\n",
		"no version":                 strings.Replace(valid, "version: \"1.0\"\n", "", 1),
		"bad version":                strings.Replace(valid, "1.0", "1", 1),
		"no change":                  strings.Replace(valid, "change: major\n", "", 1),
		"unknown change":             strings.Replace(valid, "change: major", "change: minor", 1),
		"major with a revision":      strings.Replace(valid, "1.0", "1.1", 1),
		"revision without one":       strings.Replace(valid, "change: major", "change: revision", 1),
		"no summary":                 strings.Replace(valid, "summary: What changed.\n", "", 1),
		"no draft flag":              strings.Replace(valid, "draft: true\n", "", 1),
		"unknown field":              strings.Replace(valid, "draft: true", "draft: true\ndraught: true", 1),
		"no text":                    string(platformFile("1.0", "major", "true", "")),
		"bad effective date":         strings.Replace(valid, "draft: true", "draft: true\neffective_date: soon", 1),
		"revision with an effective": strings.Replace(string(platformFile("1.1", "revision", "true", "Text")), "draft: true", "draft: true\neffective_date: 2027-03-01", 1),
	} {
		_, err := ParsePlatformDocument(models.LegalTerms, []byte(raw))
		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

// publishedVersion is an entry of documents/published.yml.
type publishedVersion struct {
	Version string `yaml:"version"`
	Change  string `yaml:"change"`
	SHA256  string `yaml:"sha256"`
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
		case entry.SHA256 != contentHash(doc.Content):
			return fmt.Errorf("the text of %s changed without a new version: people accepted the published text", version)
		case entry.Change != string(doc.Change):
			return fmt.Errorf("version %s was published as change: %s, not %s", version, entry.Change, doc.Change)
		}
		return step(version, doc.Change)
	}
	err := step(doc.Version, doc.Change)
	if err != nil || doc.Draft {
		return err
	}
	return fmt.Errorf("version %s leaves draft: add it to the end of %s in documents/published.yml:\n  - { version: %q, change: %s, sha256: %s }",
		doc.Version, doc.Kind, doc.Version, doc.Change, contentHash(doc.Content))
}

// TestEmbeddedDocuments is the CI check on the platform's own documents.
func TestEmbeddedDocuments(t *testing.T) {
	docs, err := EmbeddedDocuments()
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

func TestCheckPublished(t *testing.T) {
	entry := func(version, change, text string) publishedVersion {
		return publishedVersion{Version: version, Change: change, SHA256: contentHash(text)}
	}
	history := []publishedVersion{entry("1.0", "major", "one"), entry("1.1", "revision", "one point one")}

	for name, c := range map[string]struct {
		file    []byte
		history []publishedVersion
		want    string // empty when it passes
	}{
		"first draft":                 {platformFile("1.0", "major", "true", "one"), nil, ""},
		"published as recorded":       {platformFile("1.1", "revision", "false", "one point one"), history, ""},
		"draft of the next revision":  {platformFile("1.2", "revision", "true", "x"), history, ""},
		"draft of the next major":     {platformFile("2.0", "major", "true", "x"), history, ""},
		"text without a new version":  {platformFile("1.1", "revision", "false", "sneaky"), history, "without a new version"},
		"left draft, not recorded":    {platformFile("2.0", "major", "false", "two"), history, contentHash("two")},
		"skipped major":               {platformFile("3.0", "major", "true", "x"), history, "must be 2.0"},
		"skipped revision":            {platformFile("1.3", "revision", "true", "x"), history, "must be 1.2"},
		"revision of a major to come": {platformFile("2.1", "revision", "true", "x"), history, "must be 1.2"},
		"back to an old version":      {platformFile("1.0", "major", "false", "one"), history, "only moves forward"},
		"draft of a published one":    {platformFile("1.1", "revision", "true", "one point one"), history, "needs a new version"},
		"first one is not 1.0":        {platformFile("2.0", "major", "true", "x"), nil, "must be 1.0"},
		"first one is a revision":     {platformFile("1.1", "revision", "true", "x"), nil, "must be a major"},
		"broken history":              {platformFile("2.0", "major", "true", "x"), []publishedVersion{entry("1.0", "major", "one"), entry("1.2", "revision", "x")}, "must be 1.1"},
	} {
		err := checkPublished(parsed(t, c.file), c.history)
		if c.want == "" && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}
