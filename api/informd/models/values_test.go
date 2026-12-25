package models_test

import (
	"testing"

	"Informd/models"

	"github.com/TrieOH/ts/kit/validator"
)

func TestPosition(t *testing.T) {
	type in struct{ P *models.Position }
	for p, want := range map[models.Position]bool{1: true, 500: true, 0: false, -1: false} {
		if (validator.Validate(&in{&p}) == nil) != want {
			t.Errorf("%d: want taken=%v", p, want)
		}
	}
}
