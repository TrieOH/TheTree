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

	"golang.org/x/term"
)

const usage = `Keep your services' secrets in one place.

  run         Start a command with your secrets

Secrets:
  list        Show your projects, environments and secrets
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

To see how one works: wspr <command> --help
`

// welcome is all there is to see while logged out.
const welcome = `Keep your services' secrets in one place.

To start, log in:
  wspr login

On your own server:
  wspr login --url https://wspr.example.com
`

// details is what wspr <command> --help shows.
var details = map[string]string{
	"list": `Show your projects, environments and secrets.

  wspr list                          everything
  wspr list informd                  one project
  wspr list informd prod             one environment
  wspr list informd prod --values    with the values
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
	"run": `Start a command with your secrets in its environment.

  wspr run -- npm run dev

On a server there's no login. Give it a key from wspr keys create, as WSPR_KEY.
  wspr run --timeout 1m -- ./server    wait longer for WSPR (default 30s)
`,
}

// choosing goes under the details of commands about one environment.
const choosing = `
To work on another project or environment just once, add --project and --env.
`

// help prints what is known about command, or the whole list.
func (a *app) help(command string) error {
	text, ok := details[command]
	if !ok {
		text = usage
	}
	if a.loggedOut() {
		text, command = welcome, ""
	}
	switch command {
	case "run", "get", "set", "unset", "import", "envs", "keys":
		text += choosing
	}
	if text == usage || text == welcome {
		text = logoFor(os.Stdout, a.style) + text
	}
	return printHelp(a.out, a.style, text)
}

// aliases are other words people try first.
var aliases = map[string]string{
	"ls": "list", "rm": "unset", "project": "projects", "env": "envs", "key": "keys", "whoami": "status",
}

func main() {
	a := app{in: os.Stdin, out: os.Stdout, style: styleFor(os.Stdout), err: styleFor(os.Stderr)}
	err := a.dispatch(context.Background(), os.Args[1:])
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, fail(a.err, err))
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
	if err == nil && command == "login" {
		a.say("")
		fmt.Fprint(os.Stderr, logoFor(os.Stderr, a.err))
	}
	if errors.Is(err, errLoggedOut) && term.IsTerminal(int(a.in.Fd())) {
		a.say("%s", a.err.dim("You're not logged in, so let's do that first."))
		err = a.start(ctx, "login", []string{"--url", a.target.url})
		if err != nil {
			return err
		}
		a.say("")
		err = a.start(ctx, command, args)
	}
	if errors.Is(err, flag.ErrHelp) {
		return a.help(command)
	}
	return err
}

// loggedOut reports whether there's no login to work with here.
func (a *app) loggedOut() bool {
	here, err := target{}.resolve()
	if err != nil {
		return errors.Is(err, errLoggedOut)
	}
	_, err = (&app{target: here}).session()
	return errors.Is(err, errLoggedOut)
}

func (a *app) start(ctx context.Context, command string, args []string) error {
	switch command {
	case "help", "-h", "--help":
		return flag.ErrHelp
	case "run":
		return a.runCommand(ctx, args)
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
	a.asked = a.target
	a.target, err = a.target.resolve()
	if err != nil {
		return err
	}
	if !run.loggedOut {
		_, err = a.session()
		if err != nil {
			return err
		}
	}
	if len(rest) < run.args || (len(rest) > run.args && !run.more) {
		name := strings.Fields(command)[0]
		return fmt.Errorf("wspr %s works like this:\n\n%s", name, strings.TrimSpace(details[name]))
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
