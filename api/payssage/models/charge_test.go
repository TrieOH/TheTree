package models_test

import (
	"encoding/json"
	"strings"
	"testing"

	"payssage/models"
)

// TestItemAlwaysTellsWhatWasRefunded pins a field that a checkout may leave out
// and a response never does. omitempty in its json tag would drop it at 0.
func TestItemAlwaysTellsWhatWasRefunded(t *testing.T) {
	raw, err := json.Marshal(models.Item{Name: "ticket", Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"refunded_quantity":0`) {
		t.Errorf("item = %s, want its refunded_quantity", raw)
	}
}
