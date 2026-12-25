package models_test

import (
	"testing"

	"payssage/models"

	"github.com/TrieOH/ts/kit/validator"
)

func TestBasisPoints(t *testing.T) {
	type in struct{ B *models.BasisPoints }
	for b, want := range map[models.BasisPoints]bool{0: true, 1: true, 10000: true, -1: false, 10001: false} {
		if (validator.Validate(&in{&b}) == nil) != want {
			t.Errorf("%d: want taken=%v", b, want)
		}
	}
}
