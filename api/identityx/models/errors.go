package models

// The errors the spec can't express: one answers several problems, or its text
// isn't only its fields. Every other one is declared there and generated.

// TemplateRenderError is an email template override that does not render.
type TemplateRenderError struct{ Err error }

func (e *TemplateRenderError) Error() string {
	return "email template does not render: " + e.Err.Error()
}

func (e *TemplateRenderError) Unwrap() error { return e.Err }

// ProfileSchemaViolationError is a profile its scope's schema rejects; the
// message is the validator's.
type ProfileSchemaViolationError struct{ Err error }

func (e *ProfileSchemaViolationError) Error() string { return e.Err.Error() }

func (e *ProfileSchemaViolationError) Unwrap() error { return e.Err }

// ProviderNotConfiguredError is a known provider with no credentials in the
// scope: the platform's env, or the project's provider row. It stays by
// hand because ForProject, which isn't a member, picks the message.
type ProviderNotConfiguredError struct {
	Provider   string
	ForProject bool
}

func (e *ProviderNotConfiguredError) Error() string {
	if e.ForProject {
		return "provider not configured for this project: " + e.Provider
	}
	return "provider not configured: " + e.Provider
}
