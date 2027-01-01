package files_test

import (
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"Informd/internal/testsetup/api"
	"Informd/models"
)

func put(t *testing.T, upload models.FileUpload, content string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, upload.URL, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range upload.Headers {
		req.Header.Set(name, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
}

func TestAnsweringWithFiles(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "proof", "type": "file", "files": api.Object{"max_files": 2, "max_megabytes": 1, "kinds": []string{"pdf"}}}, api.Object{"key": "name"})
	questions := w.Answerable(form).Pages[0].Questions
	proof := questions[0].ID.String()
	upload := func(change api.Object) api.Answer {
		body := api.Object{"question_id": proof, "name": `C:\docs\proof 1.pdf`, "content_type": "application/pdf", "size": 5}
		maps.Copy(body, change)
		return w.Anyone("POST", form+"/files", body)
	}
	answer := func(files ...any) api.Answer {
		return w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{proof: files}})
	}

	upload(api.Object{"size": 2 << 20}).Problem(http.StatusBadRequest, "validation")
	upload(api.Object{"content_type": "text/html"}).Problem(http.StatusBadRequest, "validation")
	upload(api.Object{"question_id": questions[1].ID}).Problem(http.StatusBadRequest, "validation")
	var file, missing models.FileUpload
	upload(nil).Into(http.StatusCreated, &file)
	upload(nil).Into(http.StatusCreated, &missing)
	put(t, file, "hello")

	answer(missing.FileID).Problem(http.StatusBadRequest, "validation") // it never arrived
	answer(uuid.New()).Problem(http.StatusBadRequest, "validation")
	answer("proof.pdf").Problem(http.StatusBadRequest, "validation")
	w.Call("GET", form+"/files/"+file.FileID.String(), nil).Is(http.StatusNotFound) // not sent yet
	answer(file.FileID).Is(http.StatusCreated)
	answer(file.FileID).Problem(http.StatusBadRequest, "validation") // it's in another response

	var got models.FileDownload
	w.Anyone("GET", form+"/files/"+file.FileID.String(), nil).Is(http.StatusUnauthorized)
	w.CallAs(w.Person(), "GET", form+"/files/"+file.FileID.String(), nil).Is(http.StatusNotFound)
	w.Call("GET", form+"/files/"+file.FileID.String(), nil).Into(http.StatusOK, &got)
	res, err := http.Get(got.URL) //nolint:noctx // a test
	if err != nil {
		t.Fatal(err)
	}
	content, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(content) != "hello" || got.Name != "proof 1.pdf" || !strings.Contains(got.URL, "attachment") {
		t.Errorf("file = %+v with %q", got, content)
	}
}

func TestUnusedFilesGo(t *testing.T) {
	w := api.New(t)
	form := w.Form(api.Object{"key": "proof", "type": "file"})
	question := w.Answerable(form).Pages[0].Questions[0].ID.String()
	upload := func() (file models.FileUpload) {
		w.Anyone("POST", form+"/files", api.Object{"question_id": question, "name": "a", "content_type": "image/png", "size": 1}).Into(http.StatusCreated, &file)
		put(t, file, "a")
		return file
	}
	sent := upload()
	w.Anyone("POST", form+"/responses", api.Object{"answers": api.Object{question: []any{sent.FileID}}}).Is(http.StatusCreated)
	upload()
	_, err := w.DB.Pool.Exec(t.Context(), `UPDATE files SET created_at = now() - interval '2 days'`)
	if err != nil {
		t.Fatal(err)
	}
	upload() // a new one that may still be sent
	w.RunJob("files.cleanup", nil)
	if w.Storage.Len() != 2 {
		t.Errorf("%d files are left, want the one that was sent and the new one", w.Storage.Len())
	}

	// What a deleted response had goes too.
	_, err = w.DB.Pool.Exec(t.Context(), `DELETE FROM responses`)
	if err != nil {
		t.Fatal(err)
	}
	w.RunJob("files.cleanup", nil)
	if w.Storage.Len() != 1 {
		t.Errorf("%d files are left, want only the new one", w.Storage.Len())
	}
}
