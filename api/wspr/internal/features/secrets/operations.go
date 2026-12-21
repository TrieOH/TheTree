// Package secrets is the secrets feature: reading and changing an
// environment's secrets.
package secrets

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"wspr/errs"
	"wspr/internal/authz"
	"wspr/internal/envwrite"
	"wspr/internal/seal"
	"wspr/models"
	"wspr/ports"
)

// Linux refuses to start a process with a variable of 128 KiB or more.
const maxValueSize = 64 << 10

// What every shell accepts as a variable's name.
var nameFormat = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

type Deps struct {
	Secrets ports.SecretRepo
	Authz   *authz.Authz
	Writer  envwrite.Writer
	Vault   *seal.Vault
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

func (o *Operations) ListSecrets(ctx context.Context, owner, project, environment string, values *bool) ([]models.Secret, error) {
	env, err := o.Authz.Environment(ctx, models.EnvironmentRef{Owner: owner, Project: project, Environment: environment}, models.RoleRead)
	if err != nil {
		return nil, err
	}
	stored, err := o.Secrets.List(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	secrets := make([]models.Secret, len(stored))
	for i, s := range stored {
		secrets[i] = models.Secret{Name: s.Name, UpdatedAt: s.UpdatedAt}
		if values == nil || !*values {
			continue
		}
		value, err := o.Vault.OpenSecret(env.ID, s.Name, s.Sealed)
		if err != nil {
			return nil, err
		}
		secrets[i].Value = &value
	}
	return secrets, nil
}

func (o *Operations) ChangeSecrets(ctx context.Context, owner, project, environment string, body models.ChangeSecretsInput) (*models.EnvironmentVersion, error) {
	env, err := o.Authz.Environment(ctx, models.EnvironmentRef{Owner: owner, Project: project, Environment: environment}, models.RoleWrite)
	if err != nil {
		return nil, err
	}
	err = check(body)
	if err != nil {
		return nil, err
	}
	sealed := make(map[string]seal.Sealed, len(body.Set))
	for name, value := range body.Set {
		sealed[name] = o.Vault.SealSecret(env.ID, name, value)
	}
	version, err := o.Writer.Write(ctx, env.ID, func(ctx context.Context) error {
		err := o.Secrets.Delete(ctx, env.ID, body.Delete)
		if err != nil {
			return err
		}
		return o.Secrets.Set(ctx, env.ID, sealed)
	})
	if err != nil {
		return nil, err
	}
	return &models.EnvironmentVersion{Version: version}, nil
}

func check(body models.ChangeSecretsInput) error {
	if len(body.Set) == 0 && len(body.Delete) == 0 {
		return errs.ErrNothingToChange
	}
	for name, value := range body.Set {
		// wspr run takes WSPR_KEY out of the service's environment, so a
		// secret can't bring it back.
		if !nameFormat.MatchString(name) || name == "WSPR_KEY" {
			return errs.ErrInvalidSecretName
		}
		if len(value) > maxValueSize || strings.ContainsRune(value, 0) {
			return errs.ErrInvalidSecretValue
		}
	}
	for i, name := range body.Delete {
		_, alsoSet := body.Set[name]
		if alsoSet || slices.Contains(body.Delete[:i], name) {
			return errs.ErrSecretNamedTwice
		}
	}
	return nil
}
