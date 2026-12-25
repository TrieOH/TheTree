package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type CertificationTemplateKind string

const (
	CertificationTemplateKindEditionAttendance CertificationTemplateKind = "edition_attendance"
	CertificationTemplateKindProgramAttendance CertificationTemplateKind = "program_attendance"
)

// @ A certificate design template.
type CertificationTemplate struct {
	ID          uuid.UUID                 `json:"id"`
	EditionID   uuid.UUID                 `json:"edition_id"`
	Kind        CertificationTemplateKind `json:"kind"`
	Name        string                    `json:"name"`
	Description *string                   `json:"description"`
	// @ Opaque design data consumed by the certificate renderer.
	DesignData json.RawMessage `json:"design_data"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  *time.Time      `json:"updated_at"`
	DeletedAt  *time.Time      `json:"deleted_at"`
}

// @ A program link on a certification template.
type CertificationTemplateProgram struct {
	ID         uuid.UUID `json:"id"`
	TemplateID uuid.UUID `json:"template_id"`
	ProgramID  uuid.UUID `json:"program_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// @ An emitted certificate.
type Certification struct {
	ID             uuid.UUID  `json:"id"`
	EditionID      uuid.UUID  `json:"edition_id"`
	TemplateID     *uuid.UUID `json:"template_id"`
	RegistrationID uuid.UUID  `json:"registration_id"`
	UserID         uuid.UUID  `json:"user_id"`
	// @ Program the certificate was emitted for, when program-scoped.
	ProgramID *uuid.UUID `json:"program_id"`
	// @ Public hash used by the /verify/{hash} endpoint.
	VerificationHash string `json:"verification_hash"`
	// @ Whether the certificate is currently valid.
	Valid         bool       `json:"valid"`
	InvalidReason *string    `json:"invalid_reason"`
	EmailSent     bool       `json:"email_sent"`
	IssuedAt      time.Time  `json:"issued_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

// @ A failed certificate emission attempt.
type CertEmissionError struct {
	ID           uuid.UUID  `json:"id"`
	EditionID    uuid.UUID  `json:"edition_id"`
	UserID       uuid.UUID  `json:"user_id"`
	TemplateID   *uuid.UUID `json:"template_id"`
	ProgramID    *uuid.UUID `json:"program_id"`
	ErrorMessage string     `json:"error_message"`
	CreatedAt    time.Time  `json:"created_at"`
}

// @ Request body for certification template creation.
type CreateCertificationTemplateInput struct {
	EditionID   uuid.UUID                 `json:"-"`
	Kind        CertificationTemplateKind `json:"kind"        validate:"required,oneof=edition_attendance program_attendance" example:"edition_attendance"`
	Name        string                    `json:"name"        validate:"required,min=2,max=256"                               example:"Edition Attendance Certificate"`
	Description *string                   `json:"description" example:"Awarded to attendees of the edition."`
	DesignData  *map[string]any           `json:"design_data" example:"{\"background\": \"#ffffff\"}"`
}

// @ Request body for certification template updates.
type UpdateCertificationTemplateInput struct {
	TemplateID  uuid.UUID                 `json:"-"`
	Kind        CertificationTemplateKind `json:"kind"        validate:"required,oneof=edition_attendance program_attendance"`
	Name        string                    `json:"name"        validate:"required,min=2,max=256"`
	Description *string                   `json:"description"`
	DesignData  *map[string]any           `json:"design_data"`
}

// @ Result of enqueueing a program certification grant job.
type ProgramCertEmissionResult struct {
	ProgramID uuid.UUID `json:"program_id"`
	// @ True when the cert grant job was enqueued.
	Queued bool `json:"queued"`
}

type CertifyInput struct {
	EditionID        uuid.UUID
	TemplateID       *uuid.UUID
	RegistrationID   uuid.UUID
	UserID           uuid.UUID
	ProgramID        *uuid.UUID
	VerificationHash string
}

// @ Result of certificate verification.
type VerifyCertResponse struct {
	Valid      bool       `json:"valid"`
	TemplateID *uuid.UUID `json:"template_id"`
	// @ The certificate, when found.
	Cert *Certification `json:"cert"`
}

type CertEligibleAttendee struct {
	UserID         uuid.UUID
	RegistrationID uuid.UUID
	AttendeeEmail  string
	AttendeeName   string
}
