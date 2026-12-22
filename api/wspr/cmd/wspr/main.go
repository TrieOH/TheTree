// Command wspr is WSPR's client. It has no database access: the API and the
// admin commands are in cmd/wspr-server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
)

const usage = `wspr: secrets for your services

  wspr                                     where you are, and everything you have
  wspr login                               log in; it's remembered from then on
  wspr use [project] [environment]         what the commands below are about

Secrets:
  wspr list [--values]                     names, or values too
  wspr get NAME                            one value
  wspr set NAME                            asks for the value, or reads it from a pipe
  wspr set NAME=value ...                  stays in your shell's history
  wspr unset NAME ...
  wspr import <file | ->                   every value of a .env file, in one write

Projects, environments and service keys:
  wspr projects [list | create <project>]
  wspr envs [list | create <environment>]
  wspr keys [list | create <name> [--raw] | revoke <id | name>]

Start a service:
  wspr run [--timeout 30s] -- <command>    run it with its secrets, using WSPR_KEY

With one project and one environment, they're used without asking. To pick
others for one command, add --project and --env. For one folder, run wspr init
there: it writes .wspr.toml. --url or WSPR_URL picks another WSPR.
wspr logout ends the session.
`

// aliases are other words people try first.
var aliases = map[string]string{
	"ls": "list", "rm": "unset", "project": "projects", "env": "envs", "key": "keys", "whoami": "status",
}

func main() {
	a := app{in: os.Stdin, out: os.Stdout}
	err := a.dispatch(context.Background(), os.Args[1:])
	if err == nil {
		return
	}
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(usage)
		return
	}
	fmt.Fprintln(os.Stderr, "wspr:", err)
	os.Exit(1)
}

func (a *app) dispatch(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"status"}
	}
	command, args := args[0], args[1:]
	if name, ok := aliases[command]; ok {
		command = name
	}
	switch command {
	case "help", "-h", "--help":
		return flag.ErrHelp
	case "run":
		return runCommand(ctx, args)
	case "projects", "envs", "keys":
		sub := "list"
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			sub, args = args[0], args[1:]
		}
		command += " " + sub
	}
	run, ok := commands[command]
	if !ok {
		return fmt.Errorf("unknown command %q; see wspr help", command)
	}
	rest, err := a.parse(command, args)
	if err != nil {
		return err
	}
	if len(rest) < run.args || (len(rest) > run.args && !run.more) {
		return fmt.Errorf("usage: wspr %s", run.usage)
	}
	a.target, err = a.target.resolve()
	if err != nil && (!run.anywhere || !errors.Is(err, errNoURL)) {
		return err
	}
	return run.do(a, ctx, rest)
}

// parse reads flags wherever they are, before or after the arguments. Go's
// flag package alone stops at the first argument, and would silently ignore
// the --env in "set NAME=value --env prod".
func (a *app) parse(command string, args []string) (rest []string, err error) {
	fs := newFlags(command)
	fs.StringVar(&a.target.url, "url", "", "")
	fs.StringVar(&a.target.project, "project", "", "")
	fs.StringVar(&a.target.environment, "env", "", "")
	switch command {
	case "login":
		fs.BoolVar(&a.admin, "admin", false, "")
	case "list":
		fs.BoolVar(&a.values, "values", false, "")
	case "keys create":
		fs.BoolVar(&a.raw, "raw", false, "")
	}
	var literal []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, literal = args[:i], args[i+1:]
	}
	for {
		err = fs.Parse(args)
		if err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return append(rest, literal...), nil
		}
		rest, args = append(rest, args[0]), args[1:]
	}
}
