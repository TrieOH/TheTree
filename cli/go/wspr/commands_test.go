package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// answers is a WSPR by its answers: "METHOD /path" to the JSON it sends.
type answers map[string]string

const (
	oneProject = `{"items":[{"owner":"rig","slug":"app"}]}`
	oneEnv     = `{"items":[{"slug":"prod","version":3}]}`
	twoSecrets = `{"items":[{"name":"A","value":"one"},{"name":"B","value":"two"}]}` //nolint:gosec // made up
)

func full() answers {
	return answers{ //nolint:gosec // a made up token
		"POST /admin/login":                  `{"token":"t","expires_at":"2999-01-01T00:00:00Z"}`,
		"GET /me":                            `{"handle":"rig"}`,
		"GET /projects":                      oneProject,
		"GET /projects/rig/app/environments": oneEnv,
		"GET /projects/rig/app/environments/prod/secrets":   twoSecrets,
		"PATCH /projects/rig/app/environments/prod/secrets": `{"version":4}`,
	}
}

type rig struct {
	t      *testing.T
	url    string
	mu     sync.Mutex
	called []string
	added  bool // its profile
}

// newRig is a user with an empty home, in an empty folder.
func newRig(t *testing.T, serve answers) *rig {
	t.Helper()
	r := &rig{t: t}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		call := req.Method + " " + req.URL.Path
		r.mu.Lock()
		r.called = append(r.called, call)
		r.mu.Unlock()
		body, ok := serve[call]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"detail": "no " + call})
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	r.url = server.URL
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("WSPR_URL", "")
	t.Chdir(t.TempDir())
	return r
}

// wspr runs one command with input piped in.
func (r *rig) wspr(input string, args ...string) (string, error) {
	r.t.Helper()
	in, err := os.CreateTemp(r.t.TempDir(), "in")
	require.NoError(r.t, err)
	defer func() { _ = in.Close() }()
	_, err = in.WriteString(input)
	require.NoError(r.t, err)
	_, err = in.Seek(0, io.SeekStart)
	require.NoError(r.t, err)
	var out bytes.Buffer
	a := app{in: in, out: &out}
	err = a.dispatch(r.t.Context(), args)
	return out.String(), err
}

func (r *rig) login() {
	r.t.Helper()
	if !r.added {
		r.must("profile", "add", "test", r.url)
		r.added = true
	}
	_, err := r.wspr(typedLogin, "login")
	require.NoError(r.t, err)
}

func (r *rig) must(args ...string) string {
	r.t.Helper()
	out, err := r.wspr("", args...)
	require.NoError(r.t, err)
	return out
}

// stderr runs a command and returns what it said there.
func (r *rig) stderr(args ...string) string {
	r.t.Helper()
	f, err := os.CreateTemp(r.t.TempDir(), "err")
	require.NoError(r.t, err)
	defer func() { _ = f.Close() }()
	before := os.Stderr
	os.Stderr = f
	defer func() { os.Stderr = before }()
	r.must(args...)
	said, err := os.ReadFile(f.Name())
	require.NoError(r.t, err)
	return string(said)
}

func TestAfterLoginNothingElseIsNeeded(t *testing.T) {
	r := newRig(t, full())
	r.login()
	require.Equal(t, "A=one\nB=two\n", r.must("list", "--values"))
	require.Equal(t, "two\n", r.must("get", "B"))
	r.must("set", "A=three")
	require.Contains(t, r.called, "PATCH /projects/rig/app/environments/prod/secrets")
}

func TestStatus(t *testing.T) {
	r := newRig(t, full())
	r.login()
	require.Equal(t, "● Profile test  "+r.url+"\n✓ Logged in as rig\n● Using rig/app prod  2 secrets\n", r.must("status"))
}

func TestStatusBeforeChoosing(t *testing.T) {
	r := newRig(t, several())
	r.login()
	require.Equal(t, "● Profile test  "+r.url+"\n✓ Logged in as rig\n", r.must("status"))
}

func TestHelp(t *testing.T) {
	r := newRig(t, full())
	r.login()
	r.called = nil
	require.Equal(t, usage, r.must())
	require.Equal(t, usage, r.must("--help"))
	for word := range details {
		if word == "login" { // they already are
			require.NotContains(t, usage, "\n  login ")
		} else {
			require.Contains(t, usage, "\n  "+word+" ")
		}
		require.Contains(t, r.must(word, "--help"), "\n  wspr "+word)
		require.Equal(t, r.must(word, "--help"), r.must("help", word))
	}
	for name := range commands {
		word, _, _ := strings.Cut(name, " ")
		require.Contains(t, details, word)
	}
	_, err := r.wspr("", "get")
	require.ErrorContains(t, err, "wspr get works like this:")
	require.Empty(t, r.called)
}

func TestChangesSayWhichSecrets(t *testing.T) {
	r := newRig(t, full())
	r.login()
	for want, args := range map[string][]string{
		"✓ Saved A in rig/app prod.":           {"set", "A=1"}, // it's there already, but a script isn't asked
		"✓ Saved A, B and C in rig/app prod.":  {"set", "C=1", "A=1", "B=1"},
		"✓ Saved 4 secrets in rig/app prod.":   {"set", "C=1", "A=1", "B=1", "D=1"},
		"✓ Removed B and A from rig/app prod.": {"unset", "B", "A"},
	} {
		require.Contains(t, r.stderr(args...), want)
	}
}

func TestAnEmptyEnvironmentSaysHowToAddSecrets(t *testing.T) {
	r := newRig(t, several())
	r.login()
	require.Contains(t, r.stderr("list", "web", "prod"), "with wspr import <file> --project rig/web --env prod\n")
	r.must("use", "web", "prod")
	require.Contains(t, r.stderr("list", "web", "prod"), "with wspr import <file>\n")
	require.Contains(t, r.stderr("list", "web", "prod", "--profile", "test"), "with wspr import <file> --profile test\n")
	require.NotContains(t, r.stderr("list", "web", "dev"), "wspr import")
	require.Empty(t, r.must("list", "web", "prod"))
}

func TestRegisterIsNotThereYet(t *testing.T) {
	r := newRig(t, full())
	_, err := r.wspr("", "register")
	require.EqualError(t, err, "wspr register isn't implemented yet")
	require.NotContains(t, usage+welcome, "register")
}

func TestLoggedOutThereIsOnlyTheLogin(t *testing.T) {
	r := newRig(t, full())
	for _, args := range [][]string{{}, {"help"}, {"--help"}} {
		require.Equal(t, welcome, r.must(args...), args)
	}
	require.Contains(t, r.must("set", "--help"), "\n  wspr set ")
	require.Contains(t, r.must("help", "set"), "\n  wspr set ")
	require.Contains(t, r.must("run"), "\n  wspr run ")
	for _, args := range [][]string{{"list"}, {"set", "A=1"}, {"set"}, {"status"}, {"use"}, {"run", "true"}} {
		_, err := r.wspr("", args...)
		require.ErrorIs(t, err, errLoggedOut, args)
	}
	r.must("logout")
	require.Empty(t, r.called)
}

func TestAServiceAsksOursUnlessTold(t *testing.T) {
	newRig(t, full())
	got, err := target{}.resolve()
	require.NoError(t, err)
	require.True(t, got.assumed)
	require.Equal(t, hostedURL, got.url)
	t.Setenv("WSPR_URL", "https://wspr.example.com")
	got, err = target{}.resolve()
	require.NoError(t, err)
	require.False(t, got.assumed)
	require.Equal(t, "https://wspr.example.com", got.url)
}

func several() answers {
	serve := full()
	serve["GET /projects"] = `{"items":[{"owner":"rig","slug":"app"},{"owner":"rig","slug":"web"}]}`
	serve["GET /projects/rig/web/environments"] = `{"items":[{"slug":"dev"},{"slug":"prod"}]}`
	serve["GET /projects/rig/web/environments/dev/secrets"] = `{"items":[{"name":"W"}]}`
	serve["GET /projects/rig/web/environments/prod/secrets"] = `{"items":[]}`
	return serve
}

func TestAScriptIsNeverGuessedFor(t *testing.T) {
	r := newRig(t, several())
	r.login()
	_, err := r.wspr("", "unset", "A")
	require.ErrorContains(t, err, "which project? Pass --project, or run wspr use. There are: rig/app, rig/web")
	_, err = r.wspr("", "unset", "A", "--project", "web")
	require.ErrorContains(t, err, "which environment? Pass --env, or run wspr use. There are: dev, prod")
	require.NotContains(t, strings.Join(r.called, " "), "PATCH")
}

func TestUse(t *testing.T) {
	r := newRig(t, several())
	r.login()
	_, err := r.wspr("", "use", "web", "nope")
	require.ErrorContains(t, err, "There are: dev, prod")
	_, err = r.wspr("", "use", "web", "dev", "more")
	require.ErrorContains(t, err, "wspr use works like this:")
	r.must("use", "--project", "app", "--env", "prod")
	require.Contains(t, r.must("status"), "● Using rig/app prod")
	require.Contains(t, r.stderr("use", "web", "--env", "dev"), "● rig/web is now the project in use, on dev")
	require.Contains(t, r.stderr("use", "web", "dev"), "● rig/web is already the project in use, on dev")
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list"))
	require.Contains(t, r.must("status"), "● Using rig/web dev  1 secret\n")

	// Asking about something doesn't make it, or stop it from being, in use.
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list", "web"))
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list", "--project", "web"))
	require.Contains(t, r.must("status", "--project", "app"), "● Using rig/web dev")
	require.Contains(t, r.stderr("list", "web", "dev"), "● in use")
	require.NotContains(t, r.stderr("list", "web", "prod"), "in use")
	require.NotContains(t, r.stderr("list", "app"), "in use")

	// Another project's environment isn't assumed to be the one in use.
	r.called = nil
	r.must("list", "--project", "app")
	require.Contains(t, r.called, "GET /projects/rig/app/environments/prod/secrets")

	r.login() // logging in again keeps it
	require.Regexp(t, `dev +1 secret +● in use`, r.must("list"))
}

func TestUseFindsTheProjectByName(t *testing.T) {
	serve := several()
	serve["GET /projects"] = `{"items":[{"owner":"rig","slug":"app"},{"owner":"rig","slug":"you"},{"owner":"solo","slug":"site"},{"owner":"you","slug":"api"},{"owner":"you","slug":"app"}]}`
	serve["GET /projects/solo/site/environments"] = oneEnv
	serve["GET /projects/solo/site/environments/prod/secrets"] = twoSecrets
	r := newRig(t, serve)
	r.login()
	for _, name := range []string{"site", "solo", "solo/site"} { // only one it can be
		r.must("use", "rig/app")
		r.must("use", name)
		require.Contains(t, r.must("status"), "● Using solo/site prod", name)
	}

	_, err := r.wspr("", "use", "app")
	require.EqualError(t, err, `"app" can be several projects. Write one in full: rig/app, you/app`)
	_, err = r.wspr("", "use", "you") // a project and an owner
	require.EqualError(t, err, `"you" can be several projects. Write one in full: rig/you, you/api, you/app`)
	_, err = r.wspr("", "use", "nope")
	require.ErrorContains(t, err, `you have no project called "nope". There are:`+"\n  rig/app\n  rig/you\n")
	require.Contains(t, r.must("status"), "● Using solo/site prod")
}

func TestListShowsAllANameCanMean(t *testing.T) {
	serve := several()
	serve["GET /projects"] = `{"items":[{"owner":"rig","slug":"app"},{"owner":"rig","slug":"you"},{"owner":"you","slug":"api"}]}`
	for _, p := range []string{"rig/you", "you/api"} {
		serve["GET /projects/"+p+"/environments"] = oneEnv
		serve["GET /projects/"+p+"/environments/prod/secrets"] = twoSecrets
	}
	r := newRig(t, serve)
	r.login()
	require.Equal(t, "rig\n  app\n    prod  2 secrets\n  you\n    prod  2 secrets\n", r.must("list", "rig"))
	require.Equal(t, "rig\n  you\n    prod  2 secrets\n\nyou\n  api\n    prod  2 secrets\n", r.must("list", "you"))
	require.Equal(t, "A=one\nB=two\n", r.must("list", "api"))
	for _, args := range [][]string{{"list", "you", "prod"}, {"list", "you", "--values"}} {
		_, err := r.wspr("", args...)
		require.EqualError(t, err, `"you" can be several projects. Write one in full: rig/you, you/api`)
	}
	_, err := r.wspr("", "list", "nope")
	require.ErrorContains(t, err, `you have no project called "nope"`)
}

func TestTheProjectInUseIsOnlyForItsOwnWSPR(t *testing.T) {
	r := newRig(t, several())
	r.login()
	r.must("use", "web", "dev")
	got, err := target{url: "https://other.example.com"}.resolve()
	require.NoError(t, err)
	require.Equal(t, target{url: "https://other.example.com"}, got)
	_, err = r.wspr("", "list", "--url", "https://other.example.com")
	require.EqualError(t, err, "you have no profile for https://other.example.com. Add it with wspr profile add")
}

func TestAServiceNeedsNoHomeFolder(t *testing.T) {
	newRig(t, full())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("WSPR_URL", "https://wspr.example.com")
	got, err := target{}.resolve()
	require.NoError(t, err)
	require.Equal(t, "https://wspr.example.com", got.url)
}

func TestColorsOnlyChangeTheLook(t *testing.T) {
	codes := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, text := range []string{usage, welcome, details["set"], details["keys"]} {
		painted := paintHelp(style{on: true}, text)
		require.NotEqual(t, text, painted)
		require.Equal(t, strings.ReplaceAll(text, ":\n", "\n"), codes.ReplaceAllString(painted, ""))
		require.Equal(t, text, paintHelp(style{}, text))
	}
}

func TestTheLogoFitsWithoutFullColor(t *testing.T) {
	require.Equal(t, logo, style{on: true, full: true}.fit(logo))
	fitted := style{on: true}.fit(logo)
	require.NotContains(t, fitted, ";2;")
	require.Equal(t, "1;38;5;167", style{}.fit("1;38;2;206;70;104"))
	require.Equal(t, "38;5;88", style{}.fit("38;2;142;31;65"), "dark red, not magenta")
}

func TestListGoesAsDeepAsAsked(t *testing.T) {
	r := newRig(t, several())
	r.login()
	require.Equal(t, "rig\n"+
		"  app\n    prod  2 secrets\n"+
		"  web\n    dev   1 secret\n    prod  0 secrets\n", r.must("list"))
	require.Equal(t, "rig\n  web\n    dev   1 secret\n      W\n    prod  0 secrets\n", r.must("list", "web"))
	require.Equal(t, "W\n", r.must("list", "web", "dev"))
	require.Equal(t, "W\n", r.must("list", "rig/web", "dev"))
	require.Equal(t, "W\n", r.must("list", "--project", "web", "--env", "dev"))

	// Values are never spilled for everything at once.
	_, err := r.wspr("", "list", "--values")
	require.ErrorContains(t, err, "which project?")
	r.must("use", "web", "dev")
	require.Equal(t, "W\n", r.must("list", "--values"))
}
