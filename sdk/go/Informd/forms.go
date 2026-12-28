package informd

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"uuid"
)

func formPath(id uuid.UUID, more string) string { return "/forms/" + id.String() + more }

// CreateFormRequest says where a form goes: one of NamespaceID and GroupID is
// enough.
type CreateFormRequest struct {
	Title       string     `json:"title"`
	NamespaceID *uuid.UUID `json:"namespace_id,omitempty"`
	GroupID     *uuid.UUID `json:"group_id,omitempty"`
}

// CreateForm makes an empty form. SaveDraft says what it asks, and PublishForm
// opens it.
func (c *Client) CreateForm(ctx context.Context, req CreateFormRequest) (*Form, error) {
	return into[Form](ctx, c, http.MethodPost, "/forms", nil, req)
}

// FormFilter needs a NamespaceID or a GroupID. The rest can be left out.
type FormFilter struct {
	NamespaceID, GroupID, TagID *uuid.UUID
	// ExternalTagID is your app's own ID for a tag.
	ExternalTagID string
	// Archived lists only the archived forms, which are left out otherwise.
	Archived bool
}

func (c *Client) ListForms(ctx context.Context, f FormFilter) ([]Form, error) {
	query := url.Values{}
	for name, id := range map[string]*uuid.UUID{"namespace_id": f.NamespaceID, "group_id": f.GroupID, "tag_id": f.TagID} {
		if id != nil {
			query.Set(name, id.String())
		}
	}
	if f.ExternalTagID != "" {
		query.Set("external_tag_id", f.ExternalTagID)
	}
	path := "/forms"
	if f.Archived {
		path = "/forms/archived"
	}
	return listOf[Form](ctx, c, http.MethodGet, path, query, nil)
}

func (c *Client) GetForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	return into[Form](ctx, c, http.MethodGet, formPath(id, ""), nil, nil)
}

func (c *Client) RenameForm(ctx context.Context, id uuid.UUID, title string) (*Form, error) {
	return into[Form](ctx, c, http.MethodPatch, formPath(id, ""), nil, map[string]string{"title": title})
}

type tagsRequest struct {
	Tags []TagRef `json:"tags"`
}

// SetFormTags gives a form these tags and no others.
func (c *Client) SetFormTags(ctx context.Context, id uuid.UUID, tags ...TagRef) (*Form, error) {
	return into[Form](ctx, c, http.MethodPut, formPath(id, "/tags"), nil, tagsRequest{tags})
}

// SetFormSettings changes how a form is answered. Send all the settings: start
// from the ones in Form.
func (c *Client) SetFormSettings(ctx context.Context, id uuid.UUID, settings FormSettings) (*Form, error) {
	return into[Form](ctx, c, http.MethodPut, formPath(id, "/settings"), nil, settings)
}

// DuplicateForm copies what a form asks and its tags. An empty title keeps the
// same one.
func (c *Client) DuplicateForm(ctx context.Context, id uuid.UUID, title string) (*Form, error) {
	body := map[string]string{}
	if title != "" {
		body["title"] = title
	}
	return into[Form](ctx, c, http.MethodPost, formPath(id, "/duplicate"), nil, body)
}

// DuplicateGroupForms copies every form of a group with one tag, and gives the
// copies another in its place: last year's forms, for this year.
func (c *Client) DuplicateGroupForms(ctx context.Context, groupID, fromTagID uuid.UUID, to TagRef) ([]Form, error) {
	return listOf[Form](ctx, c, http.MethodPost, "/groups/"+groupID.String()+"/duplicate-forms", nil, struct {
		FromTagID uuid.UUID `json:"from_tag_id"`
		To        TagRef    `json:"to"`
	}{fromTagID, to})
}

func (c *Client) GetDraft(ctx context.Context, id uuid.UUID) (*Draft, error) {
	return into[Draft](ctx, c, http.MethodGet, formPath(id, "/draft"), nil, nil)
}

// SaveDraft saves the whole form as it should be: get the draft, change it and
// save it. Keep the IDs of what was there, or its answers are no longer put
// together. If someone saved another meanwhile, the error is "draft-changed".
func (c *Client) SaveDraft(ctx context.Context, id uuid.UUID, draft Draft) (*Draft, error) {
	if draft.Pages == nil {
		draft.Pages = []FormPage{}
	}
	return into[Draft](ctx, c, http.MethodPut, formPath(id, "/draft"), nil, draft)
}

// PublishForm makes the draft what people answer. The first time opens the
// form.
func (c *Client) PublishForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	return into[Form](ctx, c, http.MethodPost, formPath(id, "/publish"), nil, nil)
}

func (c *Client) OpenForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	return into[Form](ctx, c, http.MethodPost, formPath(id, "/open"), nil, nil)
}

func (c *Client) CloseForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	return into[Form](ctx, c, http.MethodPost, formPath(id, "/close"), nil, nil)
}

func (c *Client) ArchiveForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	return into[Form](ctx, c, http.MethodPost, formPath(id, "/archive"), nil, nil)
}

func (c *Client) UnarchiveForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	return into[Form](ctx, c, http.MethodPost, formPath(id, "/unarchive"), nil, nil)
}

// FormVersion is a published version of a form. It never changes.
type FormVersion struct {
	FormID      uuid.UUID  `json:"form_id"`
	Number      int        `json:"number"`
	PublishedBy *uuid.UUID `json:"published_by"`
	PublishedAt time.Time  `json:"published_at"`
	Definition  Definition `json:"definition"`
}

func (c *Client) GetFormVersion(ctx context.Context, id uuid.UUID, number int) (*FormVersion, error) {
	return into[FormVersion](ctx, c, http.MethodGet, formPath(id, "/versions/"+strconv.Itoa(number)), nil, nil)
}

// CreateFormLinksRequest makes private links: one for each address, or one
// anybody can use without any.
type CreateFormLinksRequest struct {
	Emails []string `json:"emails,omitempty"`
	// SendEmails has Informd email each link, up to 100 a day for a key.
	SendEmails bool       `json:"send_emails,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

func (c *Client) CreateFormLinks(ctx context.Context, id uuid.UUID, req CreateFormLinksRequest) ([]FormLink, error) {
	return listOf[FormLink](ctx, c, http.MethodPost, formPath(id, "/links"), nil, req)
}

func (c *Client) DeleteFormLink(ctx context.Context, id, linkID uuid.UUID) error {
	return c.run(ctx, http.MethodDelete, formPath(id, "/links/"+linkID.String()))
}
