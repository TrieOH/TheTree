package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// @ An offer to hand something over. Nothing changes until it's accepted.
type Transfer struct {
	ID uuid.UUID `json:"id"`
	// @ What is offered: only one of these four is set.
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	FormID         *uuid.UUID `json:"form_id"`
	// @ What it's called.
	Name string `json:"name"`
	// @ Who gets it: only one of these four is set.
	ToEmail          *string        `json:"to_email"`
	ToOrganizationID *uuid.UUID     `json:"to_organization_id"`
	ToNamespaceID    *uuid.UUID     `json:"to_namespace_id"`
	ToGroupID        *uuid.UUID     `json:"to_group_id"`
	OfferedBy        uuid.UUID      `json:"offered_by"`
	Status           TransferStatus `json:"status"`
	ExpiresAt        time.Time      `json:"expires_at"`
	CreatedAt        time.Time      `json:"created_at"`
	AnsweredAt       *time.Time     `json:"answered_at"`
}

// Place is what is offered.
func (t *Transfer) Place() Place {
	return Place{OrganizationID: t.OrganizationID, NamespaceID: t.NamespaceID, GroupID: t.GroupID, FormID: t.FormID}
}

// To is the place that gets it, empty when it's a person.
func (t *Transfer) To() Place {
	return Place{OrganizationID: t.ToOrganizationID, NamespaceID: t.ToNamespaceID, GroupID: t.ToGroupID}
}

type TransferStatus string

const (
	TransferPending   TransferStatus = "pending"
	TransferAccepted  TransferStatus = "accepted"
	TransferDeclined  TransferStatus = "declined"
	TransferCancelled TransferStatus = "cancelled"
	TransferExpired   TransferStatus = "expired"
)

// @ The body of an offer of an organization.
type OfferOrganizationInput struct {
	// @ Whose it will be. They don't need an account yet.
	Email types.Email `json:"email" validate:"required" example:"ana@example.com"`
}

// @ The body of an offer of a namespace: one of them.
type OfferNamespaceInput struct {
	Email          *types.Email `json:"email"           example:"ana@example.com"`
	OrganizationID *uuid.UUID   `json:"organization_id"`
}

// @ The body of an offer of a group.
type OfferGroupInput struct {
	NamespaceID uuid.UUID `json:"namespace_id" validate:"required"`
}

// @ The body of an offer of a form: one of them.
type OfferFormInput struct {
	// @ Only for a form of your own.
	Email       *types.Email `json:"email"        example:"ana@example.com"`
	NamespaceID *uuid.UUID   `json:"namespace_id"`
	GroupID     *uuid.UUID   `json:"group_id"`
}
