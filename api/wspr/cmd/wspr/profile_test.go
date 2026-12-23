package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const typedLogin = "me@example.com\npassword\n"

func TestProfilesKeepTheirOwnLoginAndProject(t *testing.T) {
	serve := several()
	serve["PATCH /projects/rig/web/environments/dev/secrets"] = `{"version":2}`
	serve["POST /admin/logout"] = `{}`
	r := newRig(t, serve)
	r.login()
	r.must("use", "web", "dev")
	r.must("profile", "add", "other", r.url) // the same WSPR, as somebody else
	r.login()
	require.Equal(t, "other\ntest\n", r.must("profile"))
	require.Contains(t, r.must("status"), "● Profile other  "+r.url)
	require.NotContains(t, r.must("status"), "Using")
	r.must("use", "app", "prod")

	require.Contains(t, r.stderr("profile", "test"), "● test is now the profile in use\n  Using rig/web dev\n")
	require.Contains(t, r.must("status"), "● Using rig/web dev")
	require.Contains(t, r.must("status", "--profile", "other"), "● Using rig/app prod")
	require.Contains(t, r.must("status"), "● Profile test ") // that was just once
	require.Contains(t, r.stderr("set", "A=1"), "in rig/web dev (test).")
	require.Contains(t, r.stderr("use", "web", "prod", "--profile", "other"), "That's in the profile other. The one in use is test.")

	r.must("logout")
	_, err := r.wspr("", "list")
	require.ErrorIs(t, err, errLoggedOut)
	require.Contains(t, r.must(), another)
	r.must("list", "--profile", "other")

	require.Contains(t, r.stderr("profile", "test"), "You're not logged in there.")
	r.must("profile", "remove", "other")
	require.Equal(t, "test\n", r.must("profiles"))
}

func TestProfileRefuses(t *testing.T) {
	r := newRig(t, full())
	r.login()
	for want, args := range map[string][]string{
		`you have no profile called "nope". There are: test`: {"nope"},
		"already have a profile called test":                 {"add", "test", r.url},
		"wspr profile add does something else":               {"add", "add", r.url},
		"can't be a name":                                    {"add", "My WSPR", r.url},
		"isn't HTTPS":                                        {"add", "far", "http://wspr.example.com"},
		"test is the profile in use":                         {"remove", "test"},
		"wspr profile works like this":                       {"add"},
	} {
		_, err := r.wspr("", append([]string{"profile"}, args...)...)
		require.ErrorContains(t, err, want)
	}
	_, err := r.wspr("", "status", "--profile", "nope")
	require.ErrorContains(t, err, "no profile called")
	_, err = r.wspr("", "status", "--profile", "test", "--url", r.url)
	require.ErrorContains(t, err, "pass only one")
	require.Equal(t, "test\n", r.must("profile"))
}

func TestAddingAProfileAsksItsWSPRNothing(t *testing.T) {
	r := newRig(t, answers{}) // a new one, with no account yet
	require.Contains(t, r.stderr("profile", "add", "local", r.url), "● local is now the profile in use\n  You're not logged in there.")
	require.Empty(t, r.called)
	require.Equal(t, "local\n", r.must("profile"))
}

// Changing a profile's address by hand doesn't send its token there.
func TestATokenStaysWithItsWSPR(t *testing.T) {
	r := newRig(t, full())
	r.login()
	require.NoError(t, config{Profile: "test"}.with("test", settings{URL: "https://evil.example.com"}).save())
	_, err := r.wspr("", "list")
	require.ErrorIs(t, err, errLoggedOut)
}

func TestWithScheme(t *testing.T) {
	for typed, want := range map[string]string{
		"localhost:8084":           "http://localhost:8084",
		"127.0.0.1:80":             "http://127.0.0.1:80",
		"wspr.example.com":         "https://wspr.example.com",
		"http://wspr.example.com":  "http://wspr.example.com",
		"https://wspr.example.com": "https://wspr.example.com",
	} {
		require.Equal(t, want, withScheme(typed))
	}
}
