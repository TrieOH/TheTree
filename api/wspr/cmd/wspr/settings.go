package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"wspr/internal/client"

	"github.com/BurntSushi/toml"
)

const settingsFile = ".wspr.toml"

// settings says which environment commands are about. A folder's are in its
// .wspr.toml, which holds no secrets, so it can be committed. The user's own,
// for everywhere else, are in config.toml, written by login and use.
type settings struct {
	URL         string `toml:"url,omitempty"`
	Project     string `toml:"project,omitempty"`
	Environment string `toml:"environment,omitempty"`
}

// loadSettings reads the nearest .wspr.toml, from dir up. None is fine.
func loadSettings(dir string) (settings, error) {
	for {
		s, err := readSettings(filepath.Join(dir, settingsFile))
		if !errors.Is(err, fs.ErrNotExist) {
			return s, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return settings{}, nil
		}
		dir = parent
	}
}

func readSettings(path string) (settings, error) {
	var s settings
	meta, err := toml.DecodeFile(path, &s)
	if err != nil {
		return settings{}, fmt.Errorf("%s: %w", path, err)
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return settings{}, fmt.Errorf("%s: unknown setting %q", path, unknown[0].String())
	}
	return s, nil
}

// loadDefaults reads the user's own settings. None is fine, and so is no home
// folder: a service's container may not have one.
func loadDefaults() (settings, error) {
	path, err := configPath("config.toml")
	if err != nil {
		return settings{}, nil //nolint:nilerr // see above
	}
	s, err := readSettings(path)
	if errors.Is(err, fs.ErrNotExist) {
		return settings{}, nil
	}
	return s, err
}

func (s settings) saveDefaults() error {
	raw, err := toml.Marshal(s)
	if err != nil {
		return err
	}
	return writeConfig("config.toml", raw)
}

// session is a login on one WSPR.
type session struct {
	Token     string    `json:"token"`
	Handle    string    `json:"handle"`
	ExpiresAt time.Time `json:"expires_at"`
}

// sessions is every login, by URL. A token is only ever sent to the URL it
// came from, so a .wspr.toml from a stranger's repo can't collect it.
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
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return all, nil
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

// target is what a command is about: from its flags, then WSPR_URL, then
// .wspr.toml, then the user's own settings. A missing project or environment
// is picked by app.
type target struct {
	url, project, environment string
	// assumed means nothing said which WSPR, so it's ours.
	assumed bool
}

// errLoggedOut makes a terminal ask for the login, then go on.
var errLoggedOut = errors.New("you're not logged in; run wspr login")

func (f target) resolve() (target, error) {
	dir, err := os.Getwd()
	if err != nil {
		return target{}, err
	}
	s, err := loadSettings(dir)
	if err != nil {
		return target{}, err
	}
	mine, err := loadDefaults()
	if err != nil {
		return target{}, err
	}
	t := f
	t.url = firstOf(f.url, os.Getenv("WSPR_URL"), s.URL, mine.URL)
	if t.url == "" {
		t.url, t.assumed = hostedURL, true
	}
	t.url, err = client.NormalizeURL(t.url)
	if err != nil {
		return target{}, err
	}
	t = t.with(s)
	if mine.URL == t.url {
		t = t.with(mine)
	}
	return t, nil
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
