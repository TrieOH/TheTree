package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"trieoh.com/wspr/internal/models"
)

// keys lists an environment's service keys, revokes one, or deletes revoked
// ones.
func (a *app) keys(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		return a.listKeys(ctx)
	case len(args) == 2 && args[0] == "revoke":
		return a.revokeKey(ctx, args[1])
	case args[0] == "delete" && (len(args) == 2) != (a.all && len(args) == 1):
		return a.deleteKeys(ctx, args[1:])
	case len(args) > 2 || args[0] == "revoke" || args[0] == "delete":
		return worksLikeThis("keys")
	}
	args = append(args, "")
	err := a.aim(ctx, args[0], firstOf(args[1], a.asked.environment))
	if err != nil {
		return err
	}
	return a.listKeys(ctx)
}

// loadKeys also returns their API path.
func (a *app) loadKeys(ctx context.Context) ([]models.ServiceKey, string, error) {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return nil, "", err
	}
	var keys items[models.ServiceKey]
	err = a.api(ctx, http.MethodGet, path+"/keys", nil, &keys)
	return keys.Items, path + "/keys", err
}

// listKeys shows the active keys, and with --all the revoked ones too.
func (a *app) listKeys(ctx context.Context) error {
	keys, _, err := a.loadKeys(ctx)
	if err != nil {
		return err
	}
	active, working, width := map[string]int{}, 0, 0 // active is how many have each name
	for _, k := range keys {
		if k.RevokedAt == nil {
			active[k.Name]++
			working++
		}
		if k.RevokedAt == nil || a.all {
			width = max(width, utf8.RuneCountInString(k.Name))
		}
	}
	a.say("%s  %s", a.where(), a.err.dim(count(working, "active key")))
	for _, k := range keys {
		if k.RevokedAt != nil && !a.all {
			continue
		}
		state := a.style.green("active")
		if k.RevokedAt != nil {
			state = a.style.dim("revoked " + k.RevokedAt.Local().Format(time.DateOnly))
		}
		line := a.style.rose(pad(k.Name, width)) + "  " + state + "  " + a.style.dim("created "+k.CreatedAt.Local().Format(time.DateOnly))
		if k.RevokedAt == nil && active[k.Name] > 1 { // revoking one of them takes its ID
			line += "  " + a.style.dim(k.ID.String())
		}
		if a.style.on {
			line = "  " + line
		}
		a.print(line)
	}
	if working == 0 {
		flags := a.flagsFor(a.target.project, a.target.environment, a.current(ctx, nil))
		a.say("\nCreate one with %s", a.err.rose("wspr create key <name>"+flags))
	}
	if hidden := len(keys) - working; hidden > 0 && !a.all {
		a.say("\n%s", a.err.dim(count(hidden, "revoked key")+" not shown. To see them all, add --all"))
	}
	return a.printErr
}

func (a *app) createKey(ctx context.Context, args []string) error {
	path, err := a.environmentPath(ctx)
	if err != nil {
		return err
	}
	var key models.CreatedServiceKey
	err = a.nameFor(args, func(name string) error {
		return a.api(ctx, http.MethodPost, path+"/keys", models.CreateServiceKeyInput{Name: name}, &key)
	})
	if err != nil {
		return err
	}
	if a.raw {
		a.print(key.Key)
		return a.printErr
	}
	a.done("Created the key %s for %s.", a.err.bold(key.Name), a.where())
	a.say("  Set this on the server. %s\n", a.err.bold("It won't be shown again:"))
	a.print(keyVariable + "=" + key.Key)
	a.say("\n  Then start your app there with %s", a.err.rose("wspr run -- <command>"))
	if a.target.url != hostedURL {
		a.say("  This is your own WSPR, so read %s first", a.err.rose("wspr docs wspr-server"))
	}
	return a.printErr
}

func (a *app) revokeKey(ctx context.Context, name string) error {
	keys, path, err := a.loadKeys(ctx)
	if err != nil {
		return err
	}
	var found []models.ServiceKey
	var ids []string
	for _, k := range keys {
		if k.RevokedAt == nil && (k.ID.String() == name || k.Name == name) {
			found = append(found, k)
			ids = append(ids, k.ID.String())
		}
	}
	if len(found) == 0 {
		return fmt.Errorf("%s has no active key called %q; see wspr keys", a.target, name)
	}
	if len(found) > 1 {
		return errors.New(count(len(found), "active key") + " are called " + name + ". Revoke one by its ID:\n  " + strings.Join(ids, "\n  "))
	}
	if a.canChoose() {
		err = a.confirm("Revoke the key " + a.err.bold(found[0].Name) + " of " + a.where() + "?")
		if err != nil {
			return err
		}
	}
	err = a.api(ctx, http.MethodDelete, path+"/"+found[0].ID.String(), nil, nil)
	if err != nil {
		return err
	}
	a.done("Revoked the key %s of %s.", a.err.bold(found[0].Name), a.where())
	return nil
}

// deleteKeys deletes the revoked keys with a name or ID, or all of them.
func (a *app) deleteKeys(ctx context.Context, name []string) error {
	keys, path, err := a.loadKeys(ctx)
	if err != nil {
		return err
	}
	var found []models.ServiceKey
	active := false
	for _, k := range keys {
		switch {
		case len(name) > 0 && k.ID.String() != name[0] && k.Name != name[0]:
		case k.RevokedAt == nil:
			active = true
		default:
			found = append(found, k)
		}
	}
	switch {
	case len(found) == 0 && len(name) == 0:
		a.say("%s has no revoked keys.", a.where())
		return nil
	case len(found) == 0 && active:
		return fmt.Errorf("%s still works. Turn it off first with wspr keys revoke %s", name[0], name[0])
	case len(found) == 0:
		return fmt.Errorf("%s has no revoked key called %q; see wspr keys --all", a.target, name[0])
	}
	what := count(len(found), "revoked key")
	if len(found) == 1 {
		what = "the revoked key " + a.err.bold(found[0].Name)
	}
	if a.canChoose() {
		err = a.confirm("Delete " + what + " of " + a.where() + "?")
		if err != nil {
			return err
		}
	}
	for _, k := range found {
		err = a.api(ctx, http.MethodDelete, strings.TrimSuffix(path, "keys")+"revoked-keys/"+k.ID.String(), nil, nil)
		if err != nil {
			return err
		}
	}
	a.done("Deleted %s of %s.", what, a.where())
	return nil
}
