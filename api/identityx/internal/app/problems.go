package app

import (
	"errors"

	"IdentityX/gen/problems"
	"IdentityX/models"

	fp "github.com/MintzyG/problematic"
)

// Problem answers what IdentityX's problems can't name for themselves
// (ADR-0019): the hand-written typed errors, which wrap a cause or carry
// data the spec can't declare as members. A problem that names its
// sentinel (x-problem's error) and an error listed in x-shared-errors are
// answered by problems.Mapper itself, which calls
// Problem first and tries the shared cases last; Problem is nil for an
// error it doesn't know. Named errors don't wrap named errors, so case
// order never breaks a tie. The detail is the named error's message, never
// the chain's.
func Problem(err error) *fp.Problem {
	var (
		notConfigured *models.ProviderNotConfiguredError
		render        *models.TemplateRenderError
		violation     *models.ProfileSchemaViolationError
	)
	switch {
	case errors.As(err, &notConfigured):
		return problems.ProviderNotConfigured(notConfigured.Error(), notConfigured.Provider)
	case errors.As(err, &render):
		return problems.TemplateRender(render.Error())
	case errors.As(err, &violation):
		return problems.ProfileSchemaViolation(violation.Error())
	}
	return nil
}
