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
	"trieoh.com/wspr/internal/client"
)

// usage is for people who are logged in, so it leaves out the login.
const usage = `Keep your services' secrets in one place.

  run         Start your app with its secrets
  docs        Read short guides to WSPR

Secrets:
  list        Show your projects, environments and secrets
  get         Print one secret
  set         Add or change a secret
  unset       Remove a secret
  import      Add every secret in a .env file

Projects:
  use         Choose the project and environment to work on
  create      Create a project, an environment or a key
  keys        List, revoke or delete the keys services use

Account:
  status      Show your profile, login and the project you're using
  profile     Switch between WSPR servers and logins
  logout      Log out
  version     Show which wspr this is

To see how one works: wspr <command> --help
To see what one does: wspr <command> --verbose
`

// welcome is all there is to see while logged out.
const welcome = `Keep your services' secrets in one place.

To start, log in:
  wspr login

On your own server:
  wspr profile add
`

// another is under it for people with several profiles.
const another = `
To use another profile:
  wspr profile
`

// details is what wspr <command> --help shows.
var details = map[string]string{
	"run": `Start your app with its secrets.

  wspr run -- <command>                            with the project in use
  wspr run <project> -- <command>                  asks which environment
  wspr run <project> <environment> -- <command>    with exactly that one
  wspr run --only <name>,<name> -- <command>       with just those secrets
  wspr run --timeout 1m -- <command>               waits longer for WSPR (default 30s)

Examples:
  wspr run shop dev -- npm run dev
  wspr run shop dev --only DATABASE_URL -- ./migrate.sh

On a server:
  1. On your computer, create a key with wspr create key <name>
  2. On the server, set the WSPR_KEY it gives you
  3. Start your app there with wspr run -- <command>

To read more about it: wspr docs production
`,
	"list": `Show your projects, environments and secrets.

  wspr list                                      everything
  wspr list <project>                            one project
  wspr list <owner>                              all of an owner's projects
  wspr list <project> <environment>              one environment
  wspr list <project> <environment> --values     with the values

Example:
  wspr list shop prod
`,
	"get": `Print one secret.

  wspr get <name>    prints its value and nothing else

Example:
  wspr get DATABASE_URL
`,
	"set": `Add or change a secret. It asks before replacing a value.

  wspr set <name>            asks for the value, so it stays out of your history
  wspr set <name>=<value>    takes it from here, and can be several

Examples:
  wspr set API_KEY
  wspr set PORT=8080 DEBUG=true
  wspr set TLS_CERT < cert.pem    reads the value from a file
`,
	"unset": `Remove a secret. It asks first, since there's no undo.

  wspr unset <name>    can be several

Example:
  wspr unset API_KEY
`,
	"import": `Add every secret in a .env file. It asks before replacing values.

  wspr import <file>    reads its NAME=value lines

Example:
  wspr import .env
`,
	"use": `Choose the project and environment to work on.

  wspr use                            pick both from a list
  wspr use <project>                  pick only the environment
  wspr use <project> <environment>    switch without asking

Example:
  wspr use shop prod
`,
	"create": `Create a project, an environment or a key.

  wspr create project <name>      also asks for its first environment
  wspr create env <name>          in the project in use
  wspr create key <name>          for a service, in the environment in use
  wspr create key <name> --raw    prints only the key

Examples:
  wspr create project shop
  wspr create key my-server --project shop --env dev

To create an environment or a key somewhere else, add --project and --env.
`,
	"keys": `List, revoke or delete the keys services use to get their secrets.

  wspr keys                            of the environment in use
  wspr keys <project>                  asks which environment
  wspr keys <project> <environment>    of exactly that one
  wspr keys --all                      the revoked ones too
  wspr keys revoke <name>              turns one off. It asks first: there's no undo
  wspr keys delete <name>              removes a revoked one from the list
  wspr keys delete --all               removes every revoked one

Examples:
  wspr keys shop prod
  wspr keys revoke my-server

To revoke or delete keys of another environment, add --project and --env.
To see how a server uses its key: wspr docs production
`,
	"docs": `Read short guides to WSPR.

  wspr docs           pick from a list
  wspr docs <name>    shows that one

Example:
  wspr docs production
`,
	"status": `Show your profile, login and the project you're using.

  wspr status
`,
	"profile": `Switch between WSPR servers and logins. Each profile remembers its own login
and the project you're using there.

  wspr profile                         pick from a list
  wspr profile <name>                  switch without asking
  wspr profile add                     asks for its name and address
  wspr profile add <name> <address>    adds it without asking
  wspr profile remove <name>           forgets it on this computer only

Examples:
  wspr profile add local http://localhost:8084
  wspr profile local

To use another one just once, add --profile to any command.
`,
	"login": `Log in. It's remembered on this computer.

  wspr login    asks for your email and password

To use another WSPR, add a profile: wspr profile add
`,
	"version": `Show which wspr this is, to say it when something goes wrong.

  wspr version
  wspr version --detailed    also the commit, its date and your system
`,
	"logout": `Log out.

  wspr logout    forgets the login of the profile in use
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
	if a.loggedOut() && command != "profile" && command != "docs" {
		text, command = welcome, ""
	}
	switch command {
	case "get", "set", "unset", "import":
		text += choosing
	}
	if text == usage || text == welcome {
		c, err := loadConfig()
		if text == welcome && err == nil && len(c.Profiles) > 1 {
			text += another
		}
		text = logoFor(os.Stdout, a.style) + text
	}
	return printHelp(a.out, a.style, text)
}

// aliases are other words people try first.
var aliases = map[string]string{
	"ls": "list", "rm": "unset", "new": "create", "key": "keys", "whoami": "status", "--version": "version", "-v": "version", "profiles": "profile",
}

func main() {
	a := app{in: os.Stdin, out: os.Stdout, style: styleFor(os.Stdout), err: styleFor(os.Stderr)}
	err := a.dispatch(context.Background(), os.Args[1:])
	if err == nil {
		return
	}
	if errors.Is(err, errCancelled) {
		os.Exit(130) // what Ctrl-C gives
	}
	fmt.Fprintln(os.Stderr, fail(a.err, err))
	os.Exit(1)
}

// dispatch runs the command args say, and logs how it went.
func (a *app) dispatch(ctx context.Context, args []string) error {
	a.log = newLogger(a.err, args)
	ctx = client.Observe(ctx, a.log.exchanged)
	if len(args) > 0 && args[0] == verboseFlag { // before the command too
		a.log.speak()
		args = args[1:]
	}
	err := a.obey(ctx, args)
	a.log.ended(err)
	return err
}

const verboseFlag = "--verbose"

func (a *app) obey(ctx context.Context, args []string) error {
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
	if _, known := details[command]; known {
		a.log.started(command)
	} else {
		a.log.started("an unknown command")
	}
	err := a.start(ctx, command, args)
	if err == nil && command == "login" {
		a.say("")
		fmt.Fprint(os.Stderr, logoFor(os.Stderr, a.err))
	}
	if errors.Is(err, errLoggedOut) && term.IsTerminal(int(a.in.Fd())) {
		a.say("%s", a.err.dim("You're not logged in, so let's do that first."))
		err = a.start(ctx, "login", []string{"--profile", a.target.profile})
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
		return false
	}
	_, err = (&app{target: here}).session()
	_, unknown := errors.AsType[*noProfileError](err)
	return unknown || errors.Is(err, errLoggedOut)
}

func (a *app) start(ctx context.Context, command string, args []string) error {
	switch command {
	case "help", "-h", "--help":
		return flag.ErrHelp
	case "run":
		return a.runCommand(ctx, args)
	case "register": // not in the help until it does something
		return errors.New("wspr register isn't implemented yet")
	}
	run, ok := commands[command]
	if !ok {
		return fmt.Errorf("unknown command %q; see wspr help", command)
	}
	rest, err := a.parse(command, args)
	if err != nil {
		return err
	}
	err = a.settle()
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
		return worksLikeThis(strings.Fields(command)[0])
	}
	return run.do(a, ctx, rest)
}

// settle turns what the flags said into what the command is about.
func (a *app) settle() error {
	a.asked = a.target
	from := "in use"
	switch {
	case a.asked.profile != "":
		from = "from --profile"
	case a.asked.url != "":
		from = "from --url"
	case os.Getenv("WSPR_URL") != "":
		from = "from WSPR_URL"
	}
	var err error
	a.target, err = a.target.resolve()
	if err != nil {
		return err
	}
	if a.target.profile == "" {
		a.log.add("asking %s, %s", a.target.url, from)
	} else {
		a.log.add("profile %s (%s), %s", a.target.profile, a.target.url, from)
	}
	if a.target.String() != "" && a.asked.project == "" && a.asked.environment == "" {
		a.log.add("starting from %s", a.target)
	}
	return nil
}

// worksLikeThis is the error for too few or too many words after command.
func worksLikeThis(command string) error {
	return fmt.Errorf("wspr %s works like this:\n\n%s", command, strings.TrimSpace(details[command]))
}

// parse reads the flags and arguments of any command but run.
func (a *app) parse(command string, args []string) (rest []string, err error) {
	fs := a.flags(command)
	switch command {
	case "login":
		fs.BoolVar(&a.admin, "admin", false, "")
	case "list":
		fs.BoolVar(&a.values, "values", false, "")
	case "version":
		fs.BoolVar(&a.detailed, "detailed", false, "")
	case "keys":
		fs.BoolVar(&a.all, "all", false, "")
	case "create":
		fs.BoolVar(&a.raw, "raw", false, "")
	}
	var literal []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, literal = args[:i], args[i+1:]
	}
	rest, err = parseAll(fs, args)
	return append(rest, literal...), err
}

// flags are the ones every command has.
func (a *app) flags(command string) *flag.FlagSet {
	fs := newFlags(command)
	fs.StringVar(&a.target.url, "url", "", "")
	fs.StringVar(&a.target.profile, "profile", "", "")
	fs.StringVar(&a.target.project, "project", "", "")
	fs.StringVar(&a.target.environment, "env", "", "")
	fs.BoolFunc(strings.TrimLeft(verboseFlag, "-"), "", func(string) error {
		a.log.speak()
		return nil
	})
	return fs
}

// parseAll reads flags wherever they are, before or after the arguments. Go's
// flag package alone stops at the first argument, and would silently ignore
// the --env in "set NAME=value --env prod".
func parseAll(fs *flag.FlagSet, args []string) (rest []string, err error) {
	for {
		err = fs.Parse(args)
		if err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return rest, nil
		}
		rest, args = append(rest, args[0]), args[1:]
	}
}
