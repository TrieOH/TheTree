package models

import (
	"time"
	"uuid"
)

// @ What a form's people are working on. Nobody else sees it until it's
// @ published.
type Draft struct {
	Definition

	// @ Goes up with every save.
	Revision int `json:"revision"`
}

// @ The body of saveDraft: the whole form, as it should be.
type SaveDraftInput struct {
	Definition

	// @ The revision this was made from. If someone saved another meanwhile,
	// @ this one is refused.
	Revision int `json:"revision" validate:"required"`
}

// @ A published version of a form. It never changes.
type FormVersion struct {
	FormID uuid.UUID `json:"form_id"`
	// @ 1 for the first.
	Number int `json:"number"`
	// @ Null when nobody knows.
	PublishedBy *uuid.UUID `json:"published_by"`
	PublishedAt time.Time  `json:"published_at"`
	Definition  Definition `json:"definition"`
}

// @ A version, without its questions.
type FormVersionSummary struct {
	Number      int        `json:"number"`
	PublishedBy *uuid.UUID `json:"published_by"`
	PublishedAt time.Time  `json:"published_at"`
}

// @ What someone who answers a form sees.
type AnswerableForm struct {
	Definition

	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	// @ Send it back with the answers.
	Version  int          `json:"version"`
	Settings FormSettings `json:"settings"`
	// @ If whoever is asking answered already, and can't again.
	AlreadyAnswered bool `json:"already_answered"`
	// @ What the app prepared. Null without a form session.
	Prepared *PreparedAnswers `json:"prepared"`
}
