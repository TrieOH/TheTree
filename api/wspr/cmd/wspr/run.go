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

// runCommand turns this process into the service, with its secrets in the
// environment. Signals and the exit code are then the service's own. Nothing
// is written to disk.
func runCommand(ctx context.Context, args []string) error {
	fs := newFlags("run")
	var t target
	fs.StringVar(&t.url, "url", "", "")
	patience := fs.Duration("timeout", 30*time.Second, "")
	err := fs.Parse(args) // stops at the command, whose flags are its own
	if err != nil {
		return err
	}
	command := fs.Args()
	if len(command) == 0 {
		return errors.New("what should it run? wspr run -- <command>")
	}
	key := os.Getenv(keyVariable)
	if key == "" {
		return errors.New("WSPR_KEY isn't set: it's the service's key, from wspr keys create")
	}
	t, err = t.resolve()
	if errors.Is(err, errNoURL) {
		return errors.New("which WSPR has its secrets? Set WSPR_URL, or pass --url")
	}
	if err != nil {
		return err
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	secrets, err := client.FetchSecrets(ctx, t.url, key, *patience, func(err error) {
		fmt.Fprintf(os.Stderr, "wspr: waiting up to %s for WSPR: %v\n", *patience, err)
	})
	if err != nil {
		return fmt.Errorf("couldn't get the secrets: %w", err)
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
