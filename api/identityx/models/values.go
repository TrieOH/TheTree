package models

import (
	"errors"
	"strings"

	"IdentityX/internal/handles"
)

// Handle names a person or an organization in URLs. Some words are reserved.
type Handle string

func (Handle) Rules() string { return "slug" }

func (h Handle) Validate() error { return handles.Validate(string(h)) }

// BrandSlug is a project's name in what it issues, like its API keys.
type BrandSlug string

func (BrandSlug) Rules() string { return "min=3,max=32" }

var errBrandSlug = errors.New("must have only lowercase letters, without accents")

func (b BrandSlug) Validate() error {
	if strings.Trim(string(b), "abcdefghijklmnopqrstuvwxyz") != "" {
		return errBrandSlug
	}
	return nil
}
