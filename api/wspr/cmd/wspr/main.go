// Command wspr is WSPR's client. It has no database access: the API and the
// admin commands are in cmd/wspr-server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

const usage = `Keep your services' secrets in one place.

Usage:
  wspr <command>

Secrets:
  list        Show the names of your secrets
  get         Print one secret
  set         Add or change a secret
  unset       Remove a secret
  import      Add every secret in a .env file

Projects:
  status      Show your login, projects and environments
  use         Choose the project and environment to work on
  projects    List or create projects
  envs        List or create environments
  keys        List, create or revoke the keys services use

Other:
  login       Log in
  logout      Log out
  init        Choose the project and environment for this folder
  run         Start a service with its secrets

For more about one: wspr <command> --help
`

// details is what wspr <command> --help shows.
var details = map[string]string{
	"list": `Show the names of your secrets.

  wspr list
  wspr list --values       show their values too
`,
	"get": `Print one secret.

  wspr get DATABASE_URL
`,
	"set": `Add or change a secret.

  wspr set API_KEY                 asks for the value, so it stays out of your history
  wspr set API_KEY < file          reads it from a file
  wspr set PORT=8080 DEBUG=true    several at once
`,
	"unset": `Remove secrets.

  wspr unset API_KEY
`,
	"import": `Add every secret in a .env file.

  wspr import .env
`,
	"status": `Show your login, projects and environments.

  wspr status
`,
	"use": `Choose the project and environment to work on.

  wspr use                    pick from a list
  wspr use informd prod
`,
	"projects": `List or create projects.

  wspr projects
  wspr projects create informd
`,
	"envs": `List or create a project's environments.

  wspr envs
  wspr envs create prod
`,
	"keys": `List, create or revoke the keys services use to get their secrets.

  wspr keys
  wspr keys create my-server          shows the key once
  wspr keys create my-server --raw    prints only the key
  wspr keys revoke my-server
`,
	"login": `Log in. It's remembered on this computer.

  wspr login
  wspr login --url https://wspr.example.com    another WSPR
`,
	"logout": `Log out.

  wspr logout
`,
	"init": `Choose the project and environment for this folder. It writes .wspr.toml,
which has no secrets, so you can commit it.

  wspr init
`,
	"run": `Start a service with its secrets in its environment. It needs the service's
key in WSPR_KEY, from wspr keys create.

  wspr run -- ./server
  wspr run --timeout 1m -- ./server    wait longer for WSPR (default 30s)
`,
}

// choosing goes under the details of commands about one environment.
const choosing = `
To work on another project or environment just once, add --project and --env.
`

// help prints what is known about command, or the whole list.
func help(out io.Writer, command string) {
	text, ok := details[command]
	if !ok {
		text = usage
	}
	switch command {
	case "list", "get", "set", "unset", "import", "envs", "keys":
		text += choosing
	}
	_, _ = fmt.Fprint(out, text)
}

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
	fmt.Fprintln(os.Stderr, "wspr:", err)
	os.Exit(1)
}

func (a *app) dispatch(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"help"}
	}
	command, args := args[0], args[1:]
	if command == "help" && len(args) > 0 { // wspr help set
		command, args = args[0], []string{"--help"}
	}
	if name, ok := aliases[command]; ok {
		command = name
	}
	err := a.start(ctx, command, args)
	if errors.Is(err, flag.ErrHelp) {
		help(a.out, command)
		return nil
	}
	return err
}

func (a *app) start(ctx context.Context, command string, args []string) error {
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
