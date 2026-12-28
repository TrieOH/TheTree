package models

import (
	"time"
	"uuid"
)

// @ Members see a place and what is in it. Admins change everything but its
// @ ownership, and there is one owner. An organization's plain members only
// @ see the organization itself.
type Role string

const (
	RoleMember Role = "member"
	RoleAdmin  Role = "admin"
	RoleOwner  Role = "owner"
)

func (r Role) Rank() int {
	switch r {
	case RoleMember:
		return 1
	case RoleAdmin:
		return 2
	case RoleOwner:
		return 3
	default:
		return 0
	}
}

func (r Role) String() string { return string(r) }

// Place is somewhere people have roles: only one of its IDs is set.
type Place struct {
	OrganizationID, NamespaceID, GroupID, FormID *uuid.UUID
}

// ID is the one that is set.
func (p Place) ID() uuid.UUID {
	for _, id := range []*uuid.UUID{p.OrganizationID, p.NamespaceID, p.GroupID, p.FormID} {
		if id != nil {
			return *id
		}
	}
	return uuid.Nil()
}

func AtOrganization(id uuid.UUID) Place { return Place{OrganizationID: &id} }
func AtNamespace(id uuid.UUID) Place    { return Place{NamespaceID: &id} }
func AtGroup(id uuid.UUID) Place        { return Place{GroupID: &id} }
func AtForm(id uuid.UUID) Place         { return Place{FormID: &id} }

// @ Someone in an organization, a namespace, a group or a form. Only the ID
// @ of what they are in is set.
type Member struct {
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	FormID         *uuid.UUID `json:"form_id"`
	UserID         uuid.UUID  `json:"user_id"`
	Role           Role       `json:"role"`
	// @ Who let them in. Null when nobody knows, or when they made it.
	AddedBy *uuid.UUID `json:"added_by"`
	AddedAt time.Time  `json:"added_at"`
}

// @ Something you are in. Only its own ID is set.
type Membership struct {
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	FormID         *uuid.UUID `json:"form_id"`
	// @ What the organization, namespace, group or form is called.
	Name    string    `json:"name"`
	Role    Role      `json:"role"`
	AddedAt time.Time `json:"added_at"`
}

// @ The body of a change of role.
type SetRoleInput struct {
	Role Role `json:"role" validate:"required,oneof=member admin" example:"admin"`
}
