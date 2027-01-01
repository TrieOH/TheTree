package oauth

import (
	"encoding/json"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

// Credentials are the per-deployment client credentials for a provider.
// For IdentityX these come from a project's configured provider row or,
// for platform-level logins, from the service config.
type Credentials struct {
	ClientID     string
	ClientSecret string
	// RedirectURL overrides the provider's static redirect URI when the
	// scope registers its own (e.g. a project's callback_url). Empty means
	// the provider-level value is used.
	RedirectURL string
}

// Provider is a factory for oauth2.Config values. It holds the static
// provider metadata (endpoints, scopes, userinfo URL, redirect URL) and
// mounts a config from the credentials of the caller's scope — never from
// package-level state.
type Provider struct {
	Endpoint    oauth2.Endpoint
	Scopes      []string
	Userinfo    string
	Emails      string // only GitHub's, for who keeps theirs private
	RedirectURL string
}

// Addresses are where a provider answers.
type Addresses struct{ Auth, Token, Userinfo, Emails string }

func (p Provider) Config(creds Credentials) *oauth2.Config {
	redirectURL := p.RedirectURL
	if creds.RedirectURL != "" {
		redirectURL = creds.RedirectURL
	}
	return &oauth2.Config{
		ClientID:     creds.ClientID,
		ClientSecret: creds.ClientSecret,
		RedirectURL:  redirectURL,
		Scopes:       p.Scopes,
		Endpoint:     p.Endpoint,
	}
}

// googleEndpoint is google.Endpoint, whose package also brings a client for
// Google Cloud.
var googleEndpoint = oauth2.Endpoint{ //nolint:gosec // an address, not a secret
	AuthURL:   "https://accounts.google.com/o/oauth2/auth",
	TokenURL:  "https://oauth2.googleapis.com/token",
	AuthStyle: oauth2.AuthStyleInParams,
}

type UserInfo struct {
	Sub   json.RawMessage `json:"id"`
	Email string          `json:"email"`
}

func (u UserInfo) SubString() string {
	s := strings.Trim(string(u.Sub), "\"")
	return s
}

// NewRegistry returns the supported providers with their default redirect URIs.
// Credentials are resolved per scope and passed to Provider.Config. They answer
// at their real addresses, unless override has others for them.
func NewRegistry(redirects map[string]string, override map[string]Addresses) map[string]Provider {
	providers := map[string]Provider{
		"google": {
			Endpoint:    googleEndpoint,
			Scopes:      []string{"email", "profile"},
			Userinfo:    "https://www.googleapis.com/oauth2/v2/userinfo",
			RedirectURL: redirects["google"],
		},
		"github": {
			Endpoint:    github.Endpoint,
			Scopes:      []string{"user:email"},
			Userinfo:    "https://api.github.com/user",
			Emails:      "https://api.github.com/user/emails",
			RedirectURL: redirects["github"],
		},
	}
	for name, at := range override {
		p := providers[name]
		p.Endpoint.AuthURL, p.Endpoint.TokenURL = at.Auth, at.Token
		p.Userinfo, p.Emails = at.Userinfo, at.Emails
		providers[name] = p
	}
	return providers
}

// GitHubEmail is one entry of GitHub's /user/emails response.
type GitHubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}
