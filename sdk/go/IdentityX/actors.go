package idx

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
	"uuid"
)

type AuthMethod string

const (
	PasswordAuthMethod AuthMethod = "password"
	APIKeyAuthMethod   AuthMethod = "api_key"
	GoogleAuthMethod   AuthMethod = "google"
	GithubAuthMethod   AuthMethod = "github"
)

type ActorType string

const (
	HumanActorType   ActorType = "human"
	ServiceActorType ActorType = "service"
	MachineActorType ActorType = "machine"
)

type Actor struct {
	ID         uuid.UUID        `json:"id"`
	ProjectID  *uuid.UUID       `json:"project_id"`
	AuthMethod AuthMethod       `json:"auth_method"`
	VerifiedAt *time.Time       `json:"verified_at"`
	Email      *string          `json:"email"`
	Type       ActorType        `json:"type"`
	Metadata   *json.RawMessage `json:"metadata"`
	// LastLoginAt is nil for whoever never signed in.
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	// DeactivatedAt is when the person closed their account. IdentityX
	// deletes it 30 days later, unless they sign in again before that.
	DeactivatedAt *time.Time `json:"deactivated_at"`
	DeletedAt     *time.Time `json:"deleted_at"`
}

type ActorService struct {
	client *Client
}

func (s *ActorService) GetByEmail(ctx context.Context, email string) (*Actor, error) {
	var res Actor
	req := s.client.http.R().SetContext(ctx).
		SetPathParam("project_id", s.client.projectID.String()).
		SetPathParam("email", email).
		SetResult(&res)
	err := s.client.send(req, http.MethodGet, "/projects/{project_id}/actors/{email}:by_email")
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *ActorService) GetByID(ctx context.Context, id uuid.UUID) (*Actor, error) {
	var res Actor
	req := s.client.http.R().SetContext(ctx).
		SetPathParam("project_id", s.client.projectID.String()).
		SetPathParam("id", id.String()).
		SetResult(&res)
	err := s.client.send(req, http.MethodGet, "/projects/{project_id}/actors/{id}")
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// BatchGet fetches many actors at once, in no particular order. Those that
// don't exist or belong to another project are left out. It makes one request
// per 200 IDs, and none for an empty list.
func (s *ActorService) BatchGet(ctx context.Context, ids []uuid.UUID) ([]Actor, error) {
	return batchGet[Actor](ctx, s.client, "/projects/{project_id}/actors:batch", ids)
}

// Deactivate closes the account accessToken belongs to, and ends all its
// sessions. IdentityX deletes the account 30 days later, unless the person
// signs in again before that.
func (s *ActorService) Deactivate(ctx context.Context, accessToken string) error {
	req := s.client.asCaller.R().SetContext(ctx).SetAuthToken(accessToken).SetBody(struct{}{})
	return s.client.send(req, http.MethodPost, "/auth/deactivate")
}
