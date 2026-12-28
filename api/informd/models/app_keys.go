package models

import (
	"time"
	"uuid"
)

// @ A key that lets an app use one organization, namespace or group, and what
// @ is inside of it. It acts for the place, and not for a person.
type AppKey struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	Name           string     `json:"name"`
	// @ The start of the key, to recognize it by.
	Prefix string `json:"prefix"`
	Hash   []byte `json:"-"`
	// @ Who created it. The key goes on working without them.
	CreatedBy uuid.UUID `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	// @ To the hour. Null if it was never used.
	LastUsedAt *time.Time `json:"last_used_at"`
	// @ When it stopped working. Null while it works.
	RevokedAt *time.Time `json:"revoked_at"`
}

// Place is where it belongs.
func (k *AppKey) Place() Place {
	return Place{OrganizationID: k.OrganizationID, NamespaceID: k.NamespaceID, GroupID: k.GroupID}
}

// @ A new key.
type CreatedAppKey struct {
	AppKey

	// @ The key itself, to send as `X-API-Key`. It's shown only here.
	Key string `json:"key"`
}

// @ The body of the creation of a key.
type CreateAppKeyInput struct {
	// @ What it's for, so you know which one to revoke.
	Name string `json:"name" validate:"required,max=100" example:"Shop server"`
}
