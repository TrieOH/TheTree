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

	"trieoh.com/wspr/internal/client"
)

const keyVariable = "WSPR_KEY"

// runCommand turns this process into the command, with its secrets in the
// environment. Signals and the exit code are then the command's own. Nothing
// is written to disk. A service opens its secrets with its key; without one
// it's a person, with their login.
func (a *app) runCommand(ctx context.Context, args []string) error {
	fs := newFlags("run")
	fs.StringVar(&a.target.url, "url", "", "")
	fs.StringVar(&a.target.profile, "profile", "", "")
	fs.StringVar(&a.target.project, "project", "", "")
	fs.StringVar(&a.target.environment, "env", "", "")
	patience := fs.Duration("timeout", 30*time.Second, "")
	list := fs.String("only", "", "")
	names, command, err := splitRun(fs, args)
	if err != nil {
		return err
	}
	if len(command) == 0 {
		return flag.ErrHelp
	}
	if len(names) > 2 {
		return worksLikeThis("run")
	}
	asked := a.target
	a.target, err = a.target.resolve()
	if err != nil {
		return err
	}
	path, err := findCommand(command[0], slices.Contains(args, "--"))
	if err != nil {
		return err
	}
	if len(names) > 0 {
		if os.Getenv(keyVariable) != "" {
			return errors.New("WSPR_KEY already says which project and environment; leave their names out, or unset it")
		}
		names = append(names, "")
		err = a.aim(ctx, names[0], firstOf(names[1], asked.environment))
		if err != nil {
			return err
		}
	}
	var secrets map[string]string
	key := os.Getenv(keyVariable)
	if key == "" {
		secrets, err = a.secrets(ctx)
	} else {
		secrets, err = client.FetchSecrets(ctx, a.target.url, key, *patience, func(err error) {
			fmt.Fprintf(os.Stderr, "wspr: waiting up to %s for WSPR: %v\n", *patience, err)
		})
	}
	if err != nil {
		if key != "" && a.target.assumed {
			return fmt.Errorf("couldn't get the secrets from %s: %w. If your WSPR is another one, see wspr docs wspr-server", a.target.url, err)
		}
		return fmt.Errorf("couldn't get the secrets: %w", err)
	}
	if *list != "" {
		where := "the environment of this WSPR_KEY"
		if key == "" {
			where = a.target.String()
		}
		secrets, err = only(secrets, strings.Split(*list, ","), where)
		if err != nil {
			return err
		}
	}
	if key == "" {
		a.say("%s Running with %s from %s", a.err.green("▶"), count(len(secrets), "secret"), a.where())
	}
	err = syscall.Exec(path, command, environment(os.Environ(), secrets)) //nolint:gosec // running the command it was given is the point
	return fmt.Errorf("couldn't start %s: %w", path, err)
}

// only keeps the named secrets. A missing one is an error, so a typo doesn't
// start the command without it.
func only(secrets map[string]string, names []string, where string) (map[string]string, error) {
	kept := map[string]string{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		value, ok := secrets[name]
		if !ok {
			return nil, fmt.Errorf("%s has no %q", where, name)
		}
		kept[name] = value
	}
	return kept, nil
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

// findCommand is where the command is. Without a -- before it, it may have
// been meant as a project.
func findCommand(name string, separated bool) (string, error) {
	path, err := exec.LookPath(name)
	missing := errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)
	switch {
	case missing && !separated:
		return "", fmt.Errorf("there's no command called %q. %w", name, worksLikeThis("run"))
	case missing:
		return "", fmt.Errorf("there's no command called %q", name)
	case errors.Is(err, os.ErrPermission):
		return "", fmt.Errorf("%q isn't a program that can be run", name)
	}
	return path, err
}

// splitRun separates the names and flags before the first -- from the command
// after it. Without one it's all the command, but for the flags it starts with.
func splitRun(fs *flag.FlagSet, args []string) (names, command []string, err error) {
	i := slices.Index(args, "--")
	if i < 0 {
		err = fs.Parse(args) // stops at the command, whose flags are its own
		return nil, fs.Args(), err
	}
	names, err = parseAll(fs, args[:i])
	return names, args[i+1:], err
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(discard{})
	return fs
}

// discard drops the flag package's own usage text: main prints ours.
type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
