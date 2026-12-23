package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"trieoh.com/wspr/internal/client"
)

// profile switches to another one, or adds or removes one.
func (a *app) profile(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		return a.pickProfile()
	case args[0] == "add" && len(args) <= 3:
		return a.addProfile(args[1:])
	case args[0] == "remove" && len(args) == 2:
		return a.removeProfile(ctx, args[1])
	case args[0] == "add" || args[0] == "remove" || len(args) > 1:
		return worksLikeThis("profile")
	}
	return a.switchTo(args[0])
}

// pickProfile prints the names when there's nobody to ask.
func (a *app) pickProfile() error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	names := slices.Sorted(maps.Keys(c.Profiles))
	if !a.canChoose() {
		for _, name := range names {
			a.print(name)
		}
		return a.printErr
	}
	if len(names) < 2 {
		only := firstOf(append(names, hostedName)...)
		a.say("%s is your only profile. Add another with %s", a.err.bold(only), a.err.rose("wspr profile add"))
		return nil
	}
	m := menu{question: "Which profile?", names: names, inUse: c.Profile, at: max(0, slices.Index(names, c.Profile))}
	for _, name := range names {
		m.notes = append(m.notes, shortURL(c.Profiles[name].URL))
	}
	name, err := a.choose(m)
	if err != nil {
		return err
	}
	return a.switchTo(name)
}

func shortURL(full string) string {
	_, short, _ := strings.Cut(full, "://")
	return short
}

func (a *app) switchTo(name string) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	saved, ok := c.Profiles[name]
	if !ok {
		return c.noProfile(name)
	}
	word := "now"
	if c.Profile == name {
		word = "already"
	}
	c.Profile = name
	err = c.save()
	if err != nil {
		return err
	}
	a.say("%s", a.err.bright(fmt.Sprintf("● %s is %s the profile in use", name, word)))
	there := app{target: target{profile: name, url: saved.URL}}
	_, err = there.session()
	switch {
	case errors.Is(err, errLoggedOut):
		a.say("  You're not logged in there. Log in with %s", a.err.rose("wspr login"))
	case err != nil:
		return err
	case saved.Project != "":
		a.say("  Using %s %s", a.err.accent(saved.Project), a.err.bold(saved.Environment))
	}
	if os.Getenv("WSPR_URL") != "" {
		a.say("  But WSPR_URL is set here, so commands go to %s", os.Getenv("WSPR_URL"))
	}
	return nil
}

// addProfile doesn't log in: a new WSPR may have no account to do it with yet.
func (a *app) addProfile(args []string) error {
	if len(args) < 2 && !a.canChoose() {
		return worksLikeThis("profile")
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	in := bufio.NewReader(a.in)
	args = append(args, "", "")
	name, address := args[0], args[1]

	checkNew := func(answer string) error {
		name = answer
		_, taken := c.Profiles[name]
		if taken {
			return &nameError{"you already have a profile called " + name}
		}
		if name == "add" || name == "remove" {
			return &nameError{fmt.Sprintf("%q can't be a profile's name: wspr profile %s does something else", name, name)}
		}
		return checkName(name)
	}
	if name == "" {
		err = a.askName(in, "Name: ", "", checkNew)
	} else {
		err = checkNew(name)
	}
	if err != nil {
		return err
	}

	checkAddress := func(answer string) error {
		address, err = client.NormalizeURL(withScheme(answer))
		if err == nil {
			err = client.CheckSafe(address)
		}
		if err != nil {
			return &nameError{err.Error()}
		}
		return nil
	}
	if address == "" {
		err = a.askName(in, "Address: "+a.err.dim("("+hostedURL+")")+" ", hostedURL, checkAddress)
	} else {
		err = checkAddress(address)
	}
	if err != nil {
		return err
	}

	err = c.with(name, settings{URL: address}).save()
	if err != nil {
		return err
	}
	return a.switchTo(name)
}

// withScheme lets people leave out the https://, or the http:// of their own
// computer.
func withScheme(address string) string {
	if strings.Contains(address, "://") {
		return address
	}
	u, err := url.Parse("http://" + address)
	if err == nil && client.CheckSafe(u.String()) == nil {
		return u.String()
	}
	return "https://" + address
}

func (a *app) removeProfile(ctx context.Context, name string) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	saved, ok := c.Profiles[name]
	if !ok {
		return c.noProfile(name)
	}
	if name == c.Profile {
		return fmt.Errorf("%s is the profile in use. Switch to another first with wspr profile", name)
	}
	all, err := loadSessions()
	if err != nil {
		return err
	}
	if s, in := all[name]; in {
		// Its WSPR may be gone for good, so this only tries.
		_ = client.Client{URL: saved.URL, Token: s.Token}.Call(ctx, http.MethodPost, "/admin/logout", nil, nil)
		delete(all, name)
		err = all.save()
		if err != nil {
			return err
		}
	}
	delete(c.Profiles, name)
	err = c.save()
	if err != nil {
		return err
	}
	a.done("Removed the profile %s. What's in that WSPR stays there.", a.err.bold(name))
	return nil
}

// widest is the length of the longest name.
func widest(names []string) int {
	width := 0
	for _, name := range names {
		width = max(width, utf8.RuneCountInString(name))
	}
	return width
}
