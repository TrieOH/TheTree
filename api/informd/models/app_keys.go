package models

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/fielderr"
)

// @ A key that lets an app use one organization, namespace or group, and what
// @ is inside of it. It acts for the place, and not for a person.
type AppKey struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	NamespaceID    *uuid.UUID `json:"namespace_id"`
	GroupID        *uuid.UUID `json:"group_id"`
	Name           string     `json:"name"`
	// @ The websites its form sessions work on, and go back to. Empty for any,
	// @ and then none goes back.
	Sites []string `json:"sites"`
	// @ The start of the key, to recognize it by.
	Prefix string `json:"prefix"`
	Hash   []byte `json:"-"`
	// @ Who created it. The key goes on working without them.
	CreatedBy uuid.UUID `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	// @ To the hour. Null if it was never used.
	LastUsedAt *time.Time `json:"last_used_at"`
	// @ When it stopped working. Null while it works.
	RevokedAt *time.Time `json:"revoked_at"`
}

// Place is where it belongs.
func (k *AppKey) Place() Place {
	return Place{OrganizationID: k.OrganizationID, NamespaceID: k.NamespaceID, GroupID: k.GroupID}
}

// @ A new key.
type CreatedAppKey struct {
	AppKey

	// @ The key itself, to send as `X-API-Key`. It's shown only here.
	Key string `json:"key"`
}

// @ The body of the creation of a key.
type CreateAppKeyInput struct {
	// @ What it's for, so you know which one to revoke.
	Name string `json:"name" validate:"required,max=100" example:"Shop server"`
	// @ The websites your app has, like `https://example.com`. Its form
	// @ sessions work only there, and on any website if this is left out.
	Sites []string `json:"sites" validate:"max=20" example:"[\"https://example.com\"]"`
}

// @ The body of updateKey. What is left out stays as it is.
type UpdateAppKeyInput struct {
	Name *string `json:"name" validate:"omitempty,min=1,max=100" example:"Shop server"`
	// @ All of them. Empty for any website.
	Sites *[]string `json:"sites" validate:"omitempty,max=20" example:"[\"https://example.com\"]"`
}

// Sites writes the addresses of websites the way a browser does, and says what
// is wrong with them.
func Sites(sent []string) ([]string, []fielderr.Field) {
	sites := make([]string, 0, len(sent))
	var problems []fielderr.Field
	for i, raw := range sent {
		site, ok := siteOf(raw)
		at, err := url.Parse(raw)
		if !ok || err != nil || at.User != nil || strings.Trim(at.Path, "/") != "" || at.RawQuery != "" || at.Fragment != "" {
			problems = append(problems, fielderr.Field{Field: fmt.Sprintf("sites[%d]", i), Message: "send only a website's address, like https://example.com; http is only for localhost"})
			continue
		}
		if !slices.Contains(sites, site) {
			sites = append(sites, site)
		}
	}
	return sites, problems
}

// ReturnURL is an address of the app's with which session it was. Nothing comes
// back when it isn't on one of its websites: a link of Informd's must not lead
// just anywhere.
func ReturnURL(address string, sites []string, sessionID uuid.UUID) *string {
	at, err := url.Parse(address)
	if err != nil || at.User != nil {
		return nil
	}
	site, ok := siteOf(address)
	if !ok || !slices.Contains(sites, site) {
		return nil
	}
	query := at.Query()
	query.Set("form_session", sessionID.String())
	at.RawQuery = query.Encode()
	return new(at.String())
}

// siteOf is the website an address is on, as a browser says it. Only
// localhost goes without https.
func siteOf(address string) (string, bool) {
	at, err := url.Parse(strings.ToLower(strings.TrimSpace(address)))
	if err != nil || at.Hostname() == "" {
		return "", false
	}
	local := at.Hostname() == "localhost" || at.Hostname() == "127.0.0.1"
	if at.Scheme != "https" && (at.Scheme != "http" || !local) {
		return "", false
	}
	host := at.Host
	if at.Port() == map[string]string{"https": "443", "http": "80"}[at.Scheme] {
		host = at.Hostname()
	}
	return at.Scheme + "://" + host, true
}
