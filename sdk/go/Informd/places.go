package informd

import (
	"context"
	"net/http"
	"net/url"
	"uuid"
)

type CreateNamespaceRequest struct {
	Name string `json:"name"`
	// OrganizationID is your key's organization. A namespace's or a group's key
	// can't create namespaces.
	OrganizationID uuid.UUID `json:"organization_id"`
	// ExternalID is your app's own ID for it.
	ExternalID *string `json:"external_id,omitempty"`
}

func (c *Client) CreateNamespace(ctx context.Context, req CreateNamespaceRequest) (*Namespace, error) {
	return into[Namespace](ctx, c, http.MethodPost, "/namespaces", nil, req)
}

// ListNamespaces lists the ones the key reaches. With an externalID, only the
// one your app knows by it.
func (c *Client) ListNamespaces(ctx context.Context, externalID string) ([]Namespace, error) {
	return listOf[Namespace](ctx, c, http.MethodGet, "/namespaces", external(externalID), nil)
}

func external(id string) url.Values {
	if id == "" {
		return nil
	}
	return url.Values{"external_id": {id}}
}

func (c *Client) GetNamespace(ctx context.Context, id uuid.UUID) (*Namespace, error) {
	return into[Namespace](ctx, c, http.MethodGet, "/namespaces/"+id.String(), nil, nil)
}

// UpdateRequest changes a namespace or a group. What is nil stays as it is.
type UpdateRequest struct {
	Name       *string `json:"name,omitempty"`
	ExternalID *string `json:"external_id,omitempty"`
}

func (c *Client) UpdateNamespace(ctx context.Context, id uuid.UUID, req UpdateRequest) (*Namespace, error) {
	return into[Namespace](ctx, c, http.MethodPatch, "/namespaces/"+id.String(), nil, req)
}

type CreateGroupRequest struct {
	Name string `json:"name"`
	// ExternalID is your app's own ID for it.
	ExternalID *string `json:"external_id,omitempty"`
}

func (c *Client) CreateGroup(ctx context.Context, namespaceID uuid.UUID, req CreateGroupRequest) (*Group, error) {
	return into[Group](ctx, c, http.MethodPost, "/namespaces/"+namespaceID.String()+"/groups", nil, req)
}

// ListGroups lists a namespace's groups. With an externalID, only the one your
// app knows by it.
func (c *Client) ListGroups(ctx context.Context, namespaceID uuid.UUID, externalID string) ([]Group, error) {
	return listOf[Group](ctx, c, http.MethodGet, "/namespaces/"+namespaceID.String()+"/groups", external(externalID), nil)
}

func (c *Client) GetGroup(ctx context.Context, id uuid.UUID) (*Group, error) {
	return into[Group](ctx, c, http.MethodGet, "/groups/"+id.String(), nil, nil)
}

func (c *Client) UpdateGroup(ctx context.Context, id uuid.UUID, req UpdateRequest) (*Group, error) {
	return into[Group](ctx, c, http.MethodPatch, "/groups/"+id.String(), nil, req)
}

// ListNamespaceTags lists the tags of a namespace's forms outside of any group.
func (c *Client) ListNamespaceTags(ctx context.Context, namespaceID uuid.UUID) ([]Tag, error) {
	return listOf[Tag](ctx, c, http.MethodGet, "/namespaces/"+namespaceID.String()+"/tags", nil, nil)
}

func (c *Client) ListGroupTags(ctx context.Context, groupID uuid.UUID) ([]Tag, error) {
	return listOf[Tag](ctx, c, http.MethodGet, "/groups/"+groupID.String()+"/tags", nil, nil)
}

// RenameTag renames a tag on everything that has it.
func (c *Client) RenameTag(ctx context.Context, tagID uuid.UUID, name string) (*Tag, error) {
	return into[Tag](ctx, c, http.MethodPatch, "/tags/"+tagID.String(), nil, map[string]string{"name": name})
}

// DeleteTag takes a tag off everything that has it.
func (c *Client) DeleteTag(ctx context.Context, tagID uuid.UUID) error {
	return c.run(ctx, http.MethodDelete, "/tags/"+tagID.String())
}

// Where is an organization, a namespace, a group or a form: only one of them is
// set.
type Where struct {
	OrganizationID, NamespaceID, GroupID, FormID *uuid.UUID
}

func (w Where) path() string {
	switch {
	case w.OrganizationID != nil:
		return "/organizations/" + w.OrganizationID.String()
	case w.NamespaceID != nil:
		return "/namespaces/" + w.NamespaceID.String()
	case w.GroupID != nil:
		return "/groups/" + w.GroupID.String()
	case w.FormID != nil:
		return "/forms/" + w.FormID.String()
	default:
		return ""
	}
}

// Erasure is what was erased.
type Erasure struct {
	Responses int `json:"responses"`
	// Unfinished are answers they saved and never sent.
	Unfinished int `json:"unfinished"`
}

// EraseUser erases what one of your people answered in every form there: their
// responses with files and corrections, what they saved, their sessions and
// links. It finds them in anonymous forms too, and can't be undone.
func (c *Client) EraseUser(ctx context.Context, where Where, userID string) (*Erasure, error) {
	return into[Erasure](ctx, c, http.MethodPost, where.path()+"/erase-person", nil, map[string]string{"kind": "app_user", "id": userID})
}

// EraseEmail is EraseUser for whoever has a proven address, in your app or not.
func (c *Client) EraseEmail(ctx context.Context, where Where, email string) (*Erasure, error) {
	return into[Erasure](ctx, c, http.MethodPost, where.path()+"/erase-person", nil, map[string]string{"kind": "email", "id": email})
}
