package files_test

import (
	"net/http"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func TestNotesAndPictures(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "name"})
	member := w.Joined(form, "member")
	picture := api.Object{"content_type": "image/png", "size": 5}
	w.CallAs(member, "POST", form+"/images", picture).Is(http.StatusForbidden)
	w.Call("POST", form+"/images", api.Object{"content_type": "image/svg+xml", "size": 5}).Problem(http.StatusBadRequest, "validation")
	var upload, unused models.FileUpload
	w.Call("POST", form+"/images", picture).Into(http.StatusCreated, &upload)
	w.Call("POST", form+"/images", picture).Into(http.StatusCreated, &unused)
	put(t, upload, "hello")
	put(t, unused, "hello")

	page := func(image any) api.Object {
		return api.Object{"title": "Page", "questions": []api.Object{
			{"type": "note", "title": "Welcome", "image": api.Object{"id": image, "alt": "A map"}},
			{"type": "text", "key": "name", "title": "Name"},
		}}
	}
	var draft models.Draft
	w.Call("GET", form+"/draft", nil).Into(http.StatusOK, &draft)
	wrong := w.Call("PUT", form+"/draft", api.Object{"revision": draft.Revision, "pages": []any{page(uuid.New())}})
	wrong.Problem(http.StatusBadRequest, "validation")
	if !strings.Contains(string(wrong.Body), "pages[0].questions[0].image.id") {
		t.Errorf("the problem isn't at the image: %s", wrong.Body)
	}
	w.Publish(form, page(upload.FileID))

	shown := w.Answerable(form)
	note := shown.Pages[0].Questions[0]
	res, err := http.Get(note.Image.URL) //nolint:noctx // a test
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the picture doesn't load from %s (%v)", note.Image.URL, err)
	}
	_ = res.Body.Close()
	w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{note.ID.String(): "hi"}}).Problem(http.StatusBadRequest, "validation")
	w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{}}).Is(http.StatusCreated)

	// A form with only notes asks nothing.
	only := page(upload.FileID)
	only["questions"] = only["questions"].([]api.Object)[:1]
	w.Save(form, only)
	w.Call("POST", form+"/publish", nil).Problem(http.StatusConflict, "nothing-to-ask")

	_, err = w.DB.Pool.Exec(t.Context(), `UPDATE images SET created_at = now() - interval '2 days'`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("images.cleanup", nil)
	if w.Storage.Len() != 1 {
		t.Errorf("%d pictures are left, want the one that shows", w.Storage.Len())
	}
}
