package idx

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"
	"uuid"
)

type ProfileVisibility string

const (
	PublicProfileVisibility  ProfileVisibility = "public"
	PrivateProfileVisibility ProfileVisibility = "private"
)

// Profile is what a person shows of themselves in the project.
type Profile struct {
	ActorID    uuid.UUID         `json:"actor_id"`
	Handle     *string           `json:"handle"`
	PfpURL     *string           `json:"pfp_url"`
	Visibility ProfileVisibility `json:"visibility"`
	// Data is the project's own fields, as its profile schema has them.
	Data json.RawMessage `json:"profile"`
	// SchemaVersion is the version of the profile schema Data follows.
	SchemaVersion int `json:"schema_version"`
	// Outdated is true when Data doesn't fit the project's current schema.
	Outdated  bool      `json:"outdated"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ProfileService reads profiles as the Backend, which also sees the private
// ones. Check Visibility before showing one to somebody else.
type ProfileService struct {
	client *Client
}

// Get fetches a person's profile. Someone who has none is a 404 (see
// IsNotFound).
func (s *ProfileService) Get(ctx context.Context, actorID uuid.UUID) (*Profile, error) {
	var res Profile
	req := s.client.http.R().SetContext(ctx).
		SetPathParam("project_id", s.client.projectID.String()).
		SetPathParam("actor_id", actorID.String()).
		SetResult(&res)
	err := s.client.send(req, http.MethodGet, "/projects/{project_id}/actors/{actor_id}/profile")
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// BatchGet fetches many profiles at once, in no particular order. People
// without one are left out. It makes one request per 200 IDs, and none for an
// empty list.
func (s *ProfileService) BatchGet(ctx context.Context, actorIDs []uuid.UUID) ([]Profile, error) {
	return batchGet[Profile](ctx, s.client, "/projects/{project_id}/profiles:batch", actorIDs)
}

// maxBatch is how many IdentityX gives in one request.
const maxBatch = 200

func batchGet[T any](ctx context.Context, client *Client, path string, actorIDs []uuid.UUID) ([]T, error) {
	all := make([]T, 0, len(actorIDs))
	for chunk := range slices.Chunk(actorIDs, maxBatch) {
		var res struct {
			Items []T `json:"items"`
		}
		req := client.http.R().SetContext(ctx).
			SetPathParam("project_id", client.projectID.String()).
			SetBody(map[string][]uuid.UUID{"actor_ids": chunk}).
			SetResult(&res)
		err := client.send(req, http.MethodPost, path)
		if err != nil {
			return nil, err
		}
		all = append(all, res.Items...)
	}
	return all, nil
}
