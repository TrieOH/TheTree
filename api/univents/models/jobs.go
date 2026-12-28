package models

import "uuid"

// What jobs are queued with. Their JSON is in the queue, so a field keeps its
// name.

// PurchaseExpiry is a pending purchase at its deadline.
type PurchaseExpiry struct {
	PurchaseID uuid.UUID `json:"purchase_id"`
}

// BadgeEmail is the badge of a confirmed ticket.
type BadgeEmail struct {
	EmissionID     uuid.UUID `json:"emission_id"`
	RegistrationID uuid.UUID `json:"registration_id"`
}

// GiftEmail is a confirmed ticket given to somebody without an account.
type GiftEmail struct {
	RegistrationID uuid.UUID `json:"registration_id"`
}

// EditionCertificates are those of everybody who had a ticket.
type EditionCertificates struct {
	EditionID uuid.UUID `json:"edition_id"`
}

// ProgramCertificates are those of a program's participants.
type ProgramCertificates struct {
	EditionID uuid.UUID `json:"edition_id"`
	ProgramID uuid.UUID `json:"program_id"`
}
