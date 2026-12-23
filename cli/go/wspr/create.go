package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"trieoh.com/wspr/internal/client"
	"trieoh.com/wspr/internal/models"
)

// nameError is a name that can't be used, so another one might.
type nameError struct{ message string }

func (e *nameError) Error() string { return e.message }

var (
	goodName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,37}[a-z0-9]$`) // like names.CheckSlug
	notName  = regexp.MustCompile(`[^a-z0-9_-]+`)
)

// checkName explains WSPR's rule for names, with a name that would work.
func checkName(name string) error {
	if goodName.MatchString(name) {
		return nil
	}
	message := fmt.Sprintf("%q can't be a name: use 2 to 39 lowercase letters, digits, - and _", name)
	like := strings.Trim(notName.ReplaceAllString(strings.ToLower(name), "-"), "-_")
	if goodName.MatchString(like) {
		message += ", like " + like
	}
	return &nameError{message}
}

// create makes a project, an environment or a key, asking which if it's not said.
func (a *app) create(ctx context.Context, args []string) error {
	if len(args) == 0 && a.canChoose() {
		what, err := a.choose(menu{question: "Create what?", names: []string{"project", "environment", "key"}})
		if err != nil {
			return err
		}
		args = []string{what}
	}
	if len(args) == 0 || len(args) > 2 || (len(args) == 1 && !a.canChoose()) {
		return worksLikeThis("create")
	}
	switch args[0] {
	case "project":
		return a.createProject(ctx, args[1:])
	case "env", "environment":
		return a.createEnvironment(ctx, args[1:])
	case "key":
		return a.createKey(ctx, args[1:])
	}
	return worksLikeThis("create")
}

// post creates a project or an environment. taken is the error for a name
// that's in use.
func (a *app) post(ctx context.Context, path, name, taken string, body, out any) error {
	err := checkName(name)
	if err != nil {
		return err
	}
	err = a.api(ctx, http.MethodPost, path, body, out)
	p, answered := errors.AsType[*client.ProblemError](err)
	if answered && p.Status == http.StatusConflict {
		return &nameError{taken}
	}
	return err
}

// askName asks until try takes the name. An empty answer is standard, if
// there is one.
func (a *app) askName(in *bufio.Reader, question, standard string, try func(name string) error) error {
	for {
		name, err := a.ask(in, question, false)
		if err != nil {
			return err
		}
		name = firstOf(strings.TrimSpace(name), standard)
		if name == "" {
			continue
		}
		err = try(name)
		_, again := errors.AsType[*nameError](err)
		if !again {
			return err
		}
		a.say("%s", fail(a.err, err))
	}
}

// nameFor tries the name in args, or asks for one.
func (a *app) nameFor(args []string, try func(name string) error) error {
	if len(args) > 0 {
		return try(args[0])
	}
	return a.askName(bufio.NewReader(a.in), "Name: ", "", try)
}

// createProject also makes its first environment and puts it in use, when
// there's someone to ask. A script gets just the project.
func (a *app) createProject(ctx context.Context, args []string) error {
	asking := a.canChoose()
	s, err := a.session()
	if err != nil {
		return err
	}
	in := bufio.NewReader(a.in)
	try := func(name string) error { return a.newProject(ctx, s.Handle, name) }
	if len(args) == 0 {
		err = a.askName(in, "Name: ", "", try)
	} else {
		err = try(args[0])
	}
	if err != nil {
		return err
	}
	if !asking {
		_, slug, _ := strings.Cut(a.target.project, "/")
		a.say("  Next: %s", a.err.rose("wspr create env prod --project "+slug))
		return nil
	}
	err = a.askName(in, "First environment: "+a.err.dim("(prod)")+" ", "prod", func(name string) error {
		return a.newEnvironment(ctx, name)
	})
	if err != nil {
		return err
	}
	err = a.saveInUse()
	if err != nil {
		return err
	}
	a.say("  Next: %s", a.err.rose("wspr set <name>"))
	return nil
}

// newProject creates a project of handle's, and makes it the target.
func (a *app) newProject(ctx context.Context, handle, name string) error {
	owner, slug, full := strings.Cut(name, "/")
	if !full {
		owner, slug = handle, name
	}
	if owner != handle {
		return fmt.Errorf("you can only create projects under your own handle: %s/%s", handle, slug)
	}
	var p models.Project
	err := a.post(ctx, "/projects", slug, "you already have a project called "+slug, models.CreateProjectInput{Slug: slug}, &p)
	if err != nil {
		return err
	}
	a.target.project, a.target.environment = p.Owner+"/"+p.Slug, ""
	a.done("Created %s.", a.err.accent(a.target.project))
	return nil
}

// newEnvironment creates an environment in the target's project, and makes it
// the target.
func (a *app) newEnvironment(ctx context.Context, name string) error {
	path, err := a.projectPath(ctx)
	if err != nil {
		return err
	}
	var e models.Environment
	taken := a.target.project + " already has an environment called " + name
	err = a.post(ctx, path+"/environments", name, taken, models.CreateEnvironmentInput{Slug: name}, &e)
	if err != nil {
		return err
	}
	a.target.environment = e.Slug
	return nil
}

func (a *app) createEnvironment(ctx context.Context, args []string) error {
	_, err := a.projectPath(ctx) // it may ask for the project, which goes before the name
	if err != nil {
		return err
	}
	err = a.nameFor(args, func(name string) error { return a.newEnvironment(ctx, name) })
	if err != nil {
		return err
	}
	a.done("Created %s in %s.", a.err.bold(a.target.environment), a.err.accent(a.target.project))
	return nil
}
