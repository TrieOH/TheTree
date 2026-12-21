// Package cachetags names what the edge-cached profile reads hold
// (ADR-0020). Profiles migrate to their scope's active schema when read,
// so a schema change purges every profile in its scope as well as the
// actor's own writes purging that actor's profile.
package cachetags

import (
	"context"
	"uuid"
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

// Profiles is every profile in a scope: a project's, or the platform's
// when projectID is nil.
func Profiles(projectID *uuid.UUID) string {
	if projectID == nil {
		return "profiles:platform"
	}
	return "profiles:" + projectID.String()
}

// OAuthProviders is the public OAuth provider discovery list for a scope:
// a project's, or the platform's when projectID is nil.
func OAuthProviders(projectID *uuid.UUID) string {
	if projectID == nil {
		return "oauth-providers:platform"
	}
	return "oauth-providers:" + projectID.String()
}

// ProfileSchema is the active profile schema for a scope: a project's, or
// the platform's when projectID is nil.
func ProfileSchema(projectID *uuid.UUID) string {
	if projectID == nil {
		return "profile-schema:platform"
	}
	return "profile-schema:" + projectID.String()
}

// Org is one organization's public profile and public project list.
func Org(orgID uuid.UUID) string { return "org:" + orgID.String() }

// ProjectTos is a project's current terms of service document.
func ProjectTos(projectID uuid.UUID) string { return "tos:" + projectID.String() }

// PlatformTos is the platform's current terms of service document.
func PlatformTos() string { return "tos:platform" }
