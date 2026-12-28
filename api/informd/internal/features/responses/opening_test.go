package responses_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"Informd/internal/testsetup/api"
)

func TestOpeningAndClosing(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	set := func(change api.Object) api.Answer {
		change["audience"] = "anyone"
		return w.Call("PUT", form+"/settings", change)
	}
	answer := func() api.Answer { return w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}) }
	soon, before := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)

	set(api.Object{"opens_at": soon, "closes_at": before}).Problem(http.StatusBadRequest, "validation")
	set(api.Object{"opens_at": soon}).Is(http.StatusOK)
	answer().Problem(http.StatusConflict, "opens-later")
	w.Anyone("GET", form+"/answerable", nil).Problem(http.StatusConflict, "opens-later")
	set(api.Object{"opens_at": before, "closes_at": soon}).Is(http.StatusOK)
	answer().Is(http.StatusCreated)
	set(api.Object{"closes_at": before}).Is(http.StatusOK)
	answer().Problem(http.StatusConflict, "form-not-open")

	// The last places go once, however many ask at the same moment.
	set(api.Object{"max_responses": 4}).Is(http.StatusOK)
	statuses := make([]int, 12)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = answer().Status })
	}
	wg.Wait()
	sent := 0
	for _, status := range statuses {
		if status == http.StatusCreated {
			sent++
		}
	}
	if sent != 3 {
		t.Errorf("%d got in, want the 3 places that were left", sent)
	}
	answer().Problem(http.StatusConflict, "form-took-all")
	w.Anyone("GET", form+"/answerable", nil).Problem(http.StatusConflict, "form-took-all")
}
