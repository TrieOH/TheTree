package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wspr/internal/client"

	"github.com/BurntSushi/toml"
)

const settingsFile = ".wspr.toml"

// settings is .wspr.toml: which environment a folder's commands are about.
// It holds no secrets, so it can be committed.
type settings struct {
	URL         string `toml:"url,omitempty"`
	Project     string `toml:"project,omitempty"`
	Environment string `toml:"environment,omitempty"`
}

// loadSettings reads the nearest .wspr.toml, from dir up. None is fine.
func loadSettings(dir string) (settings, error) {
	for {
		path := filepath.Join(dir, settingsFile)
		var s settings
		meta, err := toml.DecodeFile(path, &s)
		if err == nil {
			if unknown := meta.Undecoded(); len(unknown) > 0 {
				return settings{}, fmt.Errorf("%s: unknown setting %q", path, unknown[0].String())
			}
			return s, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return settings{}, fmt.Errorf("%s: %w", path, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return settings{}, nil
		}
		dir = parent
	}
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

func sessionsPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "wspr", "sessions.json"), err
}

func loadSessions() (sessions, error) {
	path, err := sessionsPath()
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

// save replaces the file whole, readable only by the user.
func (s sessions) save() error {
	path, err := sessionsPath()
	if err != nil {
		return err
	}
	err = os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "sessions-*") // made 0600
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

// target is what a command is about, from its flags, then WSPR_URL, then
// .wspr.toml.
type target struct {
	url, project, environment string
}

func (f target) resolve() (target, error) {
	dir, err := os.Getwd()
	if err != nil {
		return target{}, err
	}
	s, err := loadSettings(dir)
	if err != nil {
		return target{}, err
	}
	t := target{
		url:         firstOf(f.url, os.Getenv("WSPR_URL"), s.URL),
		project:     firstOf(f.project, s.Project),
		environment: firstOf(f.environment, s.Environment),
	}
	if t.url == "" {
		return target{}, errors.New("which WSPR? Pass --url, set WSPR_URL, or run wspr init")
	}
	t.url, err = client.NormalizeURL(t.url)
	return t, err
}

// environmentPath is the API path of the target's environment.
func (f target) environmentPath() (string, error) {
	path, err := f.projectPath()
	if err != nil {
		return "", err
	}
	if f.environment == "" {
		return "", errors.New("which environment? Pass --env, or set environment in " + settingsFile)
	}
	if strings.Contains(f.environment, "/") {
		return "", fmt.Errorf("%q isn't an environment", f.environment)
	}
	return path + "/environments/" + escape(f.environment), nil
}

func (f target) projectPath() (string, error) {
	if f.project == "" {
		return "", errors.New("which project? Pass --project owner/project, or set project in " + settingsFile)
	}
	owner, slug, ok := strings.Cut(f.project, "/")
	if !ok || owner == "" || slug == "" || strings.Contains(slug, "/") {
		return "", fmt.Errorf("%q isn't a project: write it as owner/project", f.project)
	}
	return "/projects/" + escape(owner) + "/" + escape(slug), nil
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
