package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/patch"
	"github.com/TrieOH/ts/kit/types"
)

type EventStatus string

const (
	EventStatusDraft        EventStatus = "draft"
	EventStatusActive       EventStatus = "active"
	EventStatusDiscontinued EventStatus = "discontinued"
)

// @ An event.
type Event struct {
	ID          uuid.UUID `json:"id"`
	OwnerID     uuid.UUID `json:"owner_id"`
	FullName    string    `json:"full_name"`
	Acronym     *string   `json:"acronym"`
	Slug        string    `json:"slug"`
	Description *string   `json:"description"`
	// @ Styling hints for the event's public pages.
	Style             *json.RawMessage `json:"style"`
	Status            EventStatus      `json:"status"`
	PayssageSellerID  *uuid.UUID       `json:"payssage_seller_id"`
	PayssagePublicKey *string          `json:"payssage_public_key"`
	LogoURL           *string          `json:"logo_url"`
	BannerURL         *string          `json:"banner_url"`
	ContactEmail      *string          `json:"contact_email"       validate:"omitempty,email"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         *time.Time       `json:"updated_at"`
	DeletedAt         *time.Time       `json:"deleted_at"`
}

type EventMemberRole string

const (
	EventMemberRoleOwner EventMemberRole = "owner"
	EventMemberRoleAdmin EventMemberRole = "admin"
	EventMemberRoleStaff EventMemberRole = "staff"
)

func (r EventMemberRole) Rank() int {
	switch r {
	case EventMemberRoleStaff:
		return 0
	case EventMemberRoleAdmin:
		return 1
	case EventMemberRoleOwner:
		return 2
	default:
		return 0
	}
}

func (r EventMemberRole) String() string { return string(r) }

// @ Membership of a user in an event.
type EventMember struct {
	ID        uuid.UUID       `json:"id"`
	EventID   uuid.UUID       `json:"event_id"`
	UserID    uuid.UUID       `json:"user_id"`
	Role      EventMemberRole `json:"role"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt *time.Time      `json:"updated_at"`
	DeletedAt *time.Time      `json:"deleted_at"`
}

// @ Request body for event creation.
type CreateEventInput struct {
	FullName     string       `json:"full_name"     validate:"required,min=2"                          example:"TrieOH Developers Conference"`
	Acronym      *string      `json:"acronym"       example:"TDC"`
	Slug         Slug         `json:"slug"          validate:"required"                                example:"trieoh-dev-conf"`
	Description  *string      `json:"description"   example:"A yearly gathering of TrieOH developers."`
	ContactEmail *types.Email `json:"contact_email" example:"events@trieoh.com"`
}

// @ Request body for event updates.
type PatchEventInput struct {
	EventID      uuid.UUID                `json:"-"`
	FullName     *string                  `json:"full_name,omitempty"    validate:"omitempty,min=2"`
	Acronym      patch.Field[string]      `json:"acronym,omitzero"`
	Slug         *Slug                    `json:"slug,omitempty"`
	Description  patch.Field[string]      `json:"description,omitzero"`
	LogoURL      patch.Field[types.Image] `json:"logo_url,omitzero"`
	BannerURL    patch.Field[types.Image] `json:"banner_url,omitzero"`
	ContactEmail patch.Field[types.Email] `json:"contact_email,omitzero"`
}

// @ Request body for adding an event member.
type AddEventMemberInput struct {
	Email types.Email     `json:"email" validate:"required"                         example:"user@example.com"`
	Role  EventMemberRole `json:"role"  validate:"required,oneof=owner admin staff" example:"staff"`
}

// @ Provider consent URL to send the user to, plus the event's wallet id.
type ConnectEventPaymentsResult struct {
	AuthURL  string    `json:"auth_url"  validate:"url"`
	WalletID uuid.UUID `json:"wallet_id"`
}
