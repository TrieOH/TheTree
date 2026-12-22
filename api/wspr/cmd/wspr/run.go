package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"wspr/internal/client"
)

const keyVariable = "WSPR_KEY"

// runCommand turns this process into the command, with its secrets in the
// environment. Signals and the exit code are then the command's own. Nothing
// is written to disk. A service opens its secrets with its key; without one
// it's a person, with their login.
func (a *app) runCommand(ctx context.Context, args []string) error {
	fs := newFlags("run")
	fs.StringVar(&a.target.url, "url", "", "")
	fs.StringVar(&a.target.project, "project", "", "")
	fs.StringVar(&a.target.environment, "env", "", "")
	patience := fs.Duration("timeout", 30*time.Second, "")
	err := fs.Parse(args) // stops at the command, whose flags are its own
	if err != nil {
		return err
	}
	command := fs.Args()
	if len(command) == 0 {
		return flag.ErrHelp
	}
	a.target, err = a.target.resolve()
	if err != nil {
		return err
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	var secrets map[string]string
	key := os.Getenv(keyVariable)
	switch {
	case key == "":
		secrets, err = a.secrets(ctx)
	case a.target.assumed:
		return errors.New("which WSPR has the secrets of this WSPR_KEY? Set WSPR_URL, or pass --url")
	default:
		secrets, err = client.FetchSecrets(ctx, a.target.url, key, *patience, func(err error) {
			fmt.Fprintf(os.Stderr, "wspr: waiting up to %s for WSPR: %v\n", *patience, err)
		})
	}
	if err != nil {
		return fmt.Errorf("couldn't get the secrets: %w", err)
	}
	if key == "" {
		a.say("%s Running with %s from %s", a.err.green("▶"), count(len(secrets), "secret"), a.where())
	}
	err = syscall.Exec(path, command, environment(os.Environ(), secrets)) //nolint:gosec // running the command it was given is the point
	return fmt.Errorf("couldn't start %s: %w", path, err)
}

// environment is current without WSPR_KEY and with the secrets, which win
// over variables of the same name.
func environment(current []string, secrets map[string]string) []string {
	merged := make([]string, 0, len(current)+len(secrets))
	for _, variable := range current {
		name, _, _ := strings.Cut(variable, "=")
		_, replaced := secrets[name]
		if name != keyVariable && !replaced {
			merged = append(merged, variable)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		merged = append(merged, name+"="+secrets[name])
	}
	return merged
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(discard{})
	return fs
}

// discard drops the flag package's own usage text: main prints ours.
type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
