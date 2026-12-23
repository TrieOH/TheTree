package models

import (
	"time"
	"uuid"
)

// CreateOAuthProviderInput is the payload for configuring a provider for a
// project. The secret is encrypted before it touches the database.
type CreateOAuthProviderInput struct {
	ProjectID    uuid.UUID     `json:"-"`
	Provider     OAuthProvider `json:"provider"      validate:"required,oneof=google github"`
	ClientID     string        `json:"client_id"     validate:"required,min=1"`
	ClientSecret string        `json:"client_secret" validate:"required,min=1"`
	CallbackURL  string        `json:"callback_url"  validate:"required,url"`
}

// UpdateOAuthProviderInput is the partial payload for editing a provider.
// A nil ClientID / ClientSecret / CallbackURL leaves the stored value
// untouched.
type UpdateOAuthProviderInput struct {
	OAuthProviderID uuid.UUID `json:"-"`
	ClientID        *string   `json:"client_id"     validate:"omitempty,min=1"`
	ClientSecret    *string   `json:"client_secret" validate:"omitempty,min=1"`
	CallbackURL     *string   `json:"callback_url"  validate:"omitempty,url"`
}

// OAuthLoginState is one connect attempt: the opaque state token handed to
// the provider, which credentials scope (project or platform) it was created
// for, and when it stops being valid. Consumed — deleted — by the callback.
type OAuthLoginState struct {
	ID        uuid.UUID     `json:"id"`
	State     string        `json:"-"`
	Provider  OAuthProvider `json:"provider"`
	ProjectID *uuid.UUID    `json:"project_id"`
	// TosVersion is the project's ToS version when the flow started; nil
	// when there were no terms.
	TosVersion *int `json:"tos_version"`
	// LinkActorID is the signed-in actor a link flow binds the provider
	// account to; nil for a sign-in. The login callback refuses a link
	// state and the link callback refuses a sign-in state.
	LinkActorID *uuid.UUID `json:"link_actor_id"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
}

// LinkedIdentity is one OAuth provider linked to the caller's account, as
// GET /auth/identities lists it. Provider tokens are never exposed.
type LinkedIdentity struct {
	Provider  OAuthProvider `json:"provider"`
	CreatedAt time.Time     `json:"created_at"`
}

// OAuthProviderDiscoveryItem is one provider a scope accepts logins with,
// as GET /auth/oauth-providers lists them.
type OAuthProviderDiscoveryItem struct {
	Provider OAuthProvider `json:"provider"`
}
