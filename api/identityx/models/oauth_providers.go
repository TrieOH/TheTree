package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

// CreateOAuthProviderInput is the payload for configuring a provider for a
// project. The secret is encrypted before it touches the database.
type CreateOAuthProviderInput struct {
	ProjectID uuid.UUID     `json:"-"`
	Provider  OAuthProvider `json:"provider" example:"google"`
	// @ The provider-side client ID.
	ClientID string `json:"client_id" validate:"required" example:"1234567890-abc.apps.googleusercontent.com"`
	// @ The provider-side client secret. Encrypted at rest.
	ClientSecret string `json:"client_secret" validate:"required" example:"GOCSPX-example"`
	// @ The provider redirect URI this project registered in the
	// @ provider console. Called back after consent.
	CallbackURL values.URL `json:"callback_url" validate:"required" example:"https://myapp.example.com/auth/callback"`
}

// UpdateOAuthProviderInput is the partial payload for editing a provider.
// A nil ClientID / ClientSecret / CallbackURL leaves the stored value
// untouched.
type UpdateOAuthProviderInput struct {
	OAuthProviderID uuid.UUID `json:"-"`
	// @ The provider-side client ID. Omitted keeps the stored value.
	ClientID *string `json:"client_id" validate:"omitempty,min=1"`
	// @ The provider-side client secret. Omitted keeps the stored value.
	ClientSecret *string `json:"client_secret" validate:"omitempty,min=1" example:"GOCSPX-new-secret"`
	// @ The provider redirect URI. Omitted keeps the stored value.
	CallbackURL *values.URL `json:"callback_url"`
}

// OAuthLoginState is one connect attempt: the opaque state token handed to
// the provider, which credentials scope (project or platform) it was created
// for, and when it stops being valid. Consumed — deleted — by the callback.
type OAuthLoginState struct {
	ID        uuid.UUID     `json:"id"`
	State     string        `json:"-"`
	Provider  OAuthProvider `json:"provider"`
	ProjectID *uuid.UUID    `json:"project_id"`
	// LinkActorID is the signed-in actor a link flow binds the provider
	// account to; nil for a sign-in. The login callback refuses a link
	// state and the link callback refuses a sign-in state.
	LinkActorID *uuid.UUID `json:"link_actor_id"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
}

// LinkedIdentity is one OAuth provider linked to the caller's account, as
// GET /auth/identities lists it. Provider tokens are never exposed.
// @ An OAuth provider linked to the caller's account.
type LinkedIdentity struct {
	Provider OAuthProvider `json:"provider"`
	// @ When the provider was linked.
	CreatedAt time.Time `json:"created_at"`
}

// OAuthProviderDiscoveryItem is one provider a scope accepts logins with,
// as GET /auth/oauth-providers lists them.
type OAuthProviderDiscoveryItem struct {
	// @ A provider the scope currently accepts logins with.
	Provider OAuthProvider `json:"provider"`
}
