package models

import (
	"errors"
	"regexp"
)

// Slug names an event or an edition in its URL. Unlike values.Slug it can have
// capitals: SCTI has them.
type Slug string

func (Slug) Rules() string { return "min=2,max=32" }

var (
	errSlug = errors.New("must have only letters without accents, digits, hyphens or underscores, and start and end with a letter or digit")
	slugRe  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_-]*[A-Za-z0-9])?$`)
)

func (s Slug) Validate() error {
	if !slugRe.MatchString(string(s)) {
		return errSlug
	}
	return nil
}

// VendorCode is the seller's own code for a product.
type VendorCode string

func (VendorCode) Rules() string { return "min=2,max=255" }

// Cents is a price.
type Cents int64

func (Cents) Rules() string { return "min=0" }

// AccessLevel is what a ticket opens: a program takes its own and above.
type AccessLevel int

func (AccessLevel) Rules() string { return "min=0" }
