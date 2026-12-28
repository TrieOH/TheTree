package responses_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
)

func TestCopyByEmail(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "topic", "title": "Which topic?", "type": "select", "select": api.Object{
		"display": "list", "allow_other": true, "multiple": true, "options": []api.Object{{"id": "ai", "label": "Artificial intelligence"}},
	}})
	topic := w.Answerable(form).Pages[0].Questions[0].ID.String()
	w.Call("PUT", form+"/settings", api.Object{"audience": "anyone", "anonymous": true, "email_copy": true, "thanks_url": "javascript:alert(1)"}).
		Problem(http.StatusBadRequest, "validation")
	w.Call("PUT", form+"/settings", api.Object{"audience": "anyone", "anonymous": true, "email_copy": true, "thanks_message": "See you!"}).Is(http.StatusOK)
	if got := w.Answerable(form).Settings.ThanksMessage; got == nil || *got != "See you!" {
		t.Errorf("message = %v", got)
	}

	ana := uuid.NewV7()
	body := api.Object{"answers": api.Object{topic: []any{"ai", api.Object{"other": "Rust <b>"}}}}
	w.Anyone("POST", form+"/responses", body).Is(http.StatusCreated)
	w.CallAs(ana, "POST", form+"/responses", body).Is(http.StatusCreated)
	mail := w.Sent()
	if len(mail) != 1 || mail[0].To != api.AddressOf(ana) || !strings.Contains(mail[0].Data, "Artificial intelligence, Rust &lt;b&gt;") {
		t.Fatalf("mail = %+v, want one to Ana with what she chose", mail)
	}
	var saved string
	err := w.Pool.QueryRow(t.Context(), `SELECT string_agg(r::text, ' ') FROM responses r`).Scan(&saved)
	if err != nil || strings.Contains(saved, "@") {
		t.Errorf("an anonymous form kept the address: %s (%v)", saved, err)
	}
}
