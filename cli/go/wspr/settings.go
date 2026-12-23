package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"trieoh.com/wspr/internal/client"

	"github.com/BurntSushi/toml"
)

// config is the user's config.toml, written by login, profile and use.
type config struct {
	Profile  string              `toml:"profile"` // the one in use
	Profiles map[string]settings `toml:"profiles"`
}

// settings is a profile: a WSPR, and what commands are about there.
type settings struct {
	URL         string `toml:"url"`
	Project     string `toml:"project,omitempty"`
	Environment string `toml:"environment,omitempty"`
}

// loadConfig reads the user's config. None is fine, and so is no home folder:
// a service's container may not have one.
func loadConfig() (config, error) {
	path, err := configPath("config.toml")
	if err != nil {
		return config{}, nil //nolint:nilerr // see above
	}
	var c config
	meta, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return config{}, nil
	}
	if err != nil {
		return config{}, &configError{path, err}
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return config{}, &configError{path, fmt.Errorf("unknown setting %q", unknown[0].String())}
	}
	return c, nil
}

// configError is one of our own files being unreadable.
type configError struct {
	path string
	err  error
}

func (e *configError) Error() string { return e.path + ": " + e.err.Error() }
func (e *configError) Unwrap() error { return e.err }

func (c config) save() error {
	raw, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	return writeConfig("config.toml", raw)
}

func (c config) with(name string, s settings) config {
	c.Profiles = maps.Clone(c.Profiles)
	if c.Profiles == nil {
		c.Profiles = map[string]settings{}
	}
	c.Profiles[name] = s
	return c
}

func (c config) noProfile(name string) error {
	names := slices.Sorted(maps.Keys(c.Profiles))
	if len(names) == 0 {
		return fmt.Errorf("you have no profile called %q. Add it with wspr profile add", name)
	}
	return fmt.Errorf("you have no profile called %q. There are: %s", name, strings.Join(names, ", "))
}

// at is the profile for the WSPR at url, or "": the one in use if it can be.
func (c config) at(url string) string {
	if c.Profiles[c.Profile].URL == url {
		return c.Profile
	}
	for _, name := range slices.Sorted(maps.Keys(c.Profiles)) {
		if c.Profiles[name].URL == url {
			return name
		}
	}
	return ""
}

// session is a login on the WSPR at URL. Its token is only ever sent there,
// even if the profile's address changes.
type session struct {
	URL       string    `json:"url"`
	Token     string    `json:"token"`
	Handle    string    `json:"handle"`
	ExpiresAt time.Time `json:"expires_at"`
}

// sessions is every login, by profile.
type sessions map[string]session

func configPath(name string) (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "wspr", name), err
}

func loadSessions() (sessions, error) {
	path, err := configPath("sessions.json")
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path) //nolint:gosec // our own file, in the user's config folder
	if errors.Is(err, fs.ErrNotExist) {
		return sessions{}, nil
	}
	if err != nil {
		return nil, err
	}
	all := sessions{}
	err = json.Unmarshal(raw, &all)
	if err != nil {
		return nil, &configError{path, err}
	}
	return all, nil
}

func saveSession(profile string, s session) error {
	all, err := loadSessions()
	if err != nil {
		return err
	}
	all[profile] = s
	return all.save()
}

func (s sessions) save() error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeConfig("sessions.json", raw)
}

// writeConfig replaces the file whole, readable only by the user.
func writeConfig(name string, raw []byte) error {
	path, err := configPath(name)
	if err != nil {
		return err
	}
	err = os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), name+"-*") // made 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(raw)
	err = errors.Join(err, tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// target is what a command is about: from its flags, then WSPR_URL, then the
// user's config. A missing project or environment is picked by app.
type target struct {
	// profile is empty when a URL was given and no profile has it.
	profile                   string
	url, project, environment string
	// assumed means nothing said which WSPR, so it's ours.
	assumed bool
	// several means there are other profiles, so messages say which this is.
	several bool
}

// errLoggedOut makes a terminal ask for the login, then go on.
var errLoggedOut = errors.New("you're not logged in; run wspr login")

// noProfileError is a WSPR the user never added.
type noProfileError struct{ url string }

func (e *noProfileError) Error() string {
	return "you have no profile for " + e.url + ". Add it with wspr profile add"
}

func (f target) resolve() (target, error) {
	c, err := loadConfig()
	if err != nil {
		return target{}, err
	}
	t := f
	t.several = len(c.Profiles) > 1
	if len(c.Profiles) == 0 {
		c.Profile, c.Profiles = hostedName, map[string]settings{hostedName: {URL: hostedURL}}
		t.assumed = true
	}
	given := f.url
	if f.profile == "" {
		given = firstOf(f.url, os.Getenv("WSPR_URL"))
	} else if f.url != "" {
		return target{}, errors.New("--profile and --url both say which WSPR to use; pass only one")
	}
	if given != "" {
		t.assumed = false
		t.url, err = client.NormalizeURL(given)
		if err != nil {
			return target{}, err
		}
		t.profile = c.at(t.url)
		if t.profile == "" {
			return t, nil
		}
	}
	t.profile = firstOf(t.profile, c.Profile)
	s, ok := c.Profiles[t.profile]
	if !ok {
		return target{}, c.noProfile(t.profile)
	}
	t.url, err = client.NormalizeURL(s.URL)
	if err != nil {
		return target{}, err
	}
	return t.with(s), nil
}

// with fills in what f leaves out from s. An environment only goes with its
// own project: the prod of one isn't the prod of another.
func (f target) with(s settings) target {
	f.project = firstOf(f.project, s.Project)
	if s.Project == "" || s.Project == f.project {
		f.environment = firstOf(f.environment, s.Environment)
	}
	return f
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
