// Package cachetags names what the edge-cached profile reads hold
// (ADR-0020). Profiles migrate to their scope's active schema when read,
// so a schema change purges every profile in its scope as well as the
// actor's own writes purging that actor's profile.
package cachetags

import (
	"context"
	"uuid"

	"IdentityX/models"
)

type noStoreKey struct{}

// WithNoStore attaches a callback that marks the in-flight HTTP response
// as private, no-store (suppressing shared edge caching for member views of
// private organizations).
func WithNoStore(ctx context.Context, fn func()) context.Context {
	return context.WithValue(ctx, noStoreKey{}, fn)
}

// NoStore marks the current response as private, no-store so the edge cache
// does not store it. No-op when no HTTP request is in flight.
func NoStore(ctx context.Context) {
	if fn, ok := ctx.Value(noStoreKey{}).(func()); ok && fn != nil {
		fn()
	}
}

// ProfilesByHandle is every profile read by handle. A by-handle read does
// not know the actor's scope up front, so any schema change purges them
// all; schema changes are rare.
const ProfilesByHandle = "profiles:by-handle"

// Profile is one actor's profile, however it is addressed (by project and
// actor, or by handle, whose old URL a handle change must also clear).
func Profile(actorID uuid.UUID) string { return "profile:" + actorID.String() }

// Profiles is every profile in a project. They migrate to its active schema
// when they're read, so a change of schema changes them.
func Profiles(projectID uuid.UUID) string { return "profiles:" + projectID.String() }

// PlatformProfiles is Profiles of the platform.
const PlatformProfiles = "profiles:platform"

// OAuthProviders is the public OAuth provider discovery list for a scope:
// a project's, or the platform's when projectID is nil.
func OAuthProviders(projectID *uuid.UUID) string {
	if projectID == nil {
		return "oauth-providers:platform"
	}
	return "oauth-providers:" + projectID.String()
}

// ProfileSchema is a project's active profile schema.
func ProfileSchema(projectID uuid.UUID) string { return "profile-schema:" + projectID.String() }

// PlatformProfileSchema is the platform's.
const PlatformProfileSchema = "profile-schema:platform"

// Org is one organization's public profile and public project list.
func Org(orgID uuid.UUID) string { return "org:" + orgID.String() }

// Directory is every page of the public directory of projects, a project's
// own page included. One tag for all: projects change rarely, and a project
// that appears, changes or goes can be on any page and in any search.
const Directory = "directory"

// LegalDocument is the current text and the version list of one of a project's
// legal documents.
func LegalDocument(projectID uuid.UUID, kind models.LegalDocumentKind) string {
	return "legal:" + projectID.String() + ":" + string(kind)
}

func Terms(projectID uuid.UUID) string { return LegalDocument(projectID, models.LegalTerms) }

func PrivacyPolicy(projectID uuid.UUID) string {
	return LegalDocument(projectID, models.LegalPrivacyPolicy)
}

// PlatformLegalDocument is LegalDocument of the platform's own.
func PlatformLegalDocument(kind models.LegalDocumentKind) string {
	return "legal:platform:" + string(kind)
}

// PurgeJob is the job that purges tags for a change made outside a request,
// where httpcache.Purge has no response to write them on. The Worker takes
// it off the queue itself: the kind and the shape are PurgeJob's in
// lib/ts/container-budget/src/edge.ts.
const PurgeJob = "cache.purge"

// PurgeArgs are PurgeJob's.
type PurgeArgs struct {
	Tags []string `json:"tags"`
}
