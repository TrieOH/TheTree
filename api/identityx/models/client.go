package models

import (
	"context"
	"uuid"

	"github.com/TrieOH/ts/kit/httpserver"
)

// Client is who a request came from, as it's stored: in the audit log, or with
// an acceptance. A field is nil when it isn't known, which is also what code
// outside a request sees.
//
// The IP depends on the scope: a server that sends its project's API key names
// its user's IP, and that counts only for the users of that project. The user
// agent is a hint and never proof.
type Client struct {
	IP        *string
	UserAgent *string
}

// ClientOf is the client of the request ctx belongs to, acting in project's
// scope, nil for IdentityX itself.
func ClientOf(ctx context.Context, project *uuid.UUID) Client {
	c := httpserver.ClientFrom(ctx)
	return Client{IP: known(c.Address(clientScope(project))), UserAgent: known(c.UserAgent)}
}

// LimitKey is what to count the client by in a limit on project's scope: the
// address ClientOf gives, or its /64 when that is IPv6.
func LimitKey(ctx context.Context, project *uuid.UUID) string {
	return httpserver.ClientFrom(ctx).Key(clientScope(project))
}

// clientScope names project as the kit's Client.Project does
// (api_keys.KeyProject). IdentityX itself has no keys, so no server can name
// an IP there.
func clientScope(project *uuid.UUID) string {
	if project == nil {
		return ""
	}
	return project.String()
}

func known(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
