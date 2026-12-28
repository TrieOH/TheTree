package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type FieldType string

const (
	FieldTypeString   FieldType = "string"
	FieldTypeEmail    FieldType = "email"
	FieldTypeInt      FieldType = "int"
	FieldTypeFloat    FieldType = "float"
	FieldTypeBool     FieldType = "bool"
	FieldTypeDate     FieldType = "date"
	FieldTypeTime     FieldType = "time"
	FieldTypeDatetime FieldType = "datetime"
	FieldTypeSelect   FieldType = "select"
	FieldTypeFile     FieldType = "file"
	FieldTypePhone    FieldType = "phone"
	FieldTypeURL      FieldType = "url"
)

type SelectBehaviour string

const (
	SelectBehaviourCheckbox         SelectBehaviour = "checkbox"
	SelectBehaviourRadio            SelectBehaviour = "radio"
	SelectBehaviourDropdownCheckbox SelectBehaviour = "dropdown-checkbox"
	SelectBehaviourDropdownRadio    SelectBehaviour = "dropdown-radio"
)

type SelectValueType string

const (
	SelectValueTypeString   SelectValueType = "string"
	SelectValueTypeEmail    SelectValueType = "email"
	SelectValueTypeInt      SelectValueType = "int"
	SelectValueTypeFloat    SelectValueType = "float"
	SelectValueTypeDate     SelectValueType = "date"
	SelectValueTypeTime     SelectValueType = "time"
	SelectValueTypeDatetime SelectValueType = "datetime"
	SelectValueTypePhone    SelectValueType = "phone"
	SelectValueTypeURL      SelectValueType = "url"
)

// @ A question definition.
type Field struct {
	ID     uuid.UUID `json:"id"`
	StepID uuid.UUID `json:"step_id" validate:"required"`
	// @ Stable identifier for the field within the form.
	Key          string    `json:"key"           validate:"required,max=64"`
	Title        string    `json:"title"         validate:"required,max=255"`
	Description  *string   `json:"description"`
	PositionHint int       `json:"position_hint" validate:"required,gte=1"`
	Required     bool      `json:"required"`
	Type         FieldType `json:"type"          validate:"required"`
	// @ Placeholder value, when the field type supports it.
	Placeholder  *json.RawMessage `json:"placeholder,omitempty"`
	DefaultValue *json.RawMessage `json:"default_value,omitempty"`
	// @ Type-specific configuration.
	Config    *json.RawMessage `json:"config,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// @ Select configuration for a `select` field.
type FieldSelectConfig struct {
	FieldID   uuid.UUID       `json:"field_id"`
	Behaviour SelectBehaviour `json:"behaviour"  validate:"required"`
	ValueType SelectValueType `json:"value_type" validate:"required"`
	// @ The selectable options. Opaque per the API contract (the Go
	// @ model stores them as JSON); conventionally objects with
	// @ `label` and `value`, where `value` is a string or number
	// @ matching `value_type`.
	// @type []any
	Options json.RawMessage `json:"options" validate:"required"`
}

// @ Select configuration to attach to a new field.
type CreateFieldSelectConfigRequest struct {
	Behaviour SelectBehaviour `json:"behaviour"  validate:"required"`
	ValueType SelectValueType `json:"value_type" validate:"required"`
	// @ The selectable options. Opaque per the API contract (the Go
	// @ model stores them as JSON); conventionally objects with
	// @ `label` and `value`, where `value` is a string or number
	// @ matching `value_type`.
	Options []map[string]any `json:"options" validate:"required"`
}

// CreateFieldInput is the unencoded input for creating a field. SelectConfig is
// required only when Type is FieldTypeSelect.
// @ Request body for field creation.
type CreateFieldInput struct {
	FormID       uuid.UUID       `json:"-"`
	StepID       uuid.UUID       `json:"-"`
	Key          string          `json:"key"           validate:"required,max=64"  example:"full_name"`
	Title        string          `json:"title"         validate:"required,max=255" example:"Full name"`
	Description  *string         `json:"description"   example:"As on your ID."`
	PositionHint Position        `json:"position_hint" validate:"required"         example:"1"`
	Required     bool            `json:"required"      example:"true"`
	Type         FieldType       `json:"type"          validate:"required"         example:"string"`
	Placeholder  *map[string]any `json:"placeholder"`
	DefaultValue *map[string]any `json:"default_value"`
	Config       *map[string]any `json:"config"`
	// @ Required when `type` is `select`.
	SelectConfig *CreateFieldSelectConfigRequest `json:"select_config"`
}

// @ Request body for editing a select configuration (same shape as
// @ `CreateFieldSelectConfigRequest`).
type EditSelectConfigInput struct {
	FieldID   uuid.UUID       `json:"-"`
	Behaviour SelectBehaviour `json:"behaviour"  validate:"required" example:"dropdown-radio"`
	ValueType SelectValueType `json:"value_type" validate:"required" example:"string"`
	// @ The selectable options. Opaque per the API contract (the Go
	// @ model stores them as JSON); conventionally objects with
	// @ `label` and `value`, where `value` is a string or number
	// @ matching `value_type`.
	Options []map[string]any `json:"options" validate:"required" example:"[{\"label\": \"Option A\", \"value\": \"a\"}, {\"label\": \"Option B\", \"value\": \"b\"}]"`
}

// @ Entry for bulk field editing.
type UpdateFieldRequest struct {
	Config       *map[string]any                 `json:"config"`
	DefaultValue *map[string]any                 `json:"default_value"`
	Description  *string                         `json:"description"`
	ID           uuid.UUID                       `json:"id"                      validate:"required"`
	Key          string                          `json:"key"                     validate:"required,max=64"`
	Placeholder  *map[string]any                 `json:"placeholder"`
	PositionHint Position                        `json:"position_hint"           validate:"required"`
	Required     bool                            `json:"required"`
	SelectConfig *CreateFieldSelectConfigRequest `json:"select_config,omitempty"`
	Title        string                          `json:"title"                   validate:"required,max=255"`
	Type         FieldType                       `json:"type"                    validate:"required"`
}
