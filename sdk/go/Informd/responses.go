package informd

import (
	"context"
	"encoding/json"
	"io"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"uuid"
)

// ResponseFilter says which responses. All that is set has to match.
type ResponseFilter struct {
	TagID *uuid.UUID
	// ExternalTagID is your app's own ID for a tag.
	ExternalTagID string
	Since, Until  time.Time
	// RespondentID is your app's own ID for a person, or an account's.
	RespondentID string
	Email        string
	// QuestionID is whoever answered the question, and with Answer, whoever
	// answered that: an option's ID, or the whole answer.
	QuestionID *uuid.UUID
	Answer     string
}

func (f ResponseFilter) query() url.Values {
	query := url.Values{}
	for name, value := range map[string]string{"external_tag_id": f.ExternalTagID, "respondent_id": f.RespondentID, "email": f.Email, "answer": f.Answer} {
		if value != "" {
			query.Set(name, value)
		}
	}
	for name, id := range map[string]*uuid.UUID{"tag_id": f.TagID, "question_id": f.QuestionID} {
		if id != nil {
			query.Set(name, id.String())
		}
	}
	for name, at := range map[string]time.Time{"since": f.Since, "until": f.Until} {
		if !at.IsZero() {
			query.Set(name, at.Format(time.RFC3339Nano))
		}
	}
	return query
}

type ResponsePage struct {
	Items []ReceivedResponse `json:"items"`
	// NextCursor asks for the older ones. Nil when there are none.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

// maxPage is the largest page Informd gives.
const maxPage = 200

// ListResponses is one page of them, the newest first. cursor is the page
// before's NextCursor, and a limit of 0 is Informd's own.
func (c *Client) ListResponses(ctx context.Context, formID uuid.UUID, f ResponseFilter, cursor *uuid.UUID, limit int) (*ResponsePage, error) {
	query := f.query()
	if cursor != nil {
		query.Set("cursor", cursor.String())
	}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	return into[ResponsePage](ctx, c, http.MethodGet, formPath(formID, "/responses"), query, nil)
}

// Responses goes through all of them, the newest first, asking for a page at a
// time. It stops at the first error.
func (c *Client) Responses(ctx context.Context, formID uuid.UUID, f ResponseFilter) iter.Seq2[ReceivedResponse, error] {
	return func(yield func(ReceivedResponse, error) bool) {
		var cursor *uuid.UUID
		for {
			page, err := c.ListResponses(ctx, formID, f, cursor, maxPage)
			if err != nil {
				yield(ReceivedResponse{}, err)
				return
			}
			for i := range page.Items {
				if !yield(page.Items[i], nil) {
					return
				}
			}
			cursor = page.NextCursor
			if cursor == nil {
				return
			}
		}
	}
}

func responsePath(formID, responseID uuid.UUID, more string) string {
	return formPath(formID, "/responses/"+responseID.String()+more)
}

func (c *Client) GetResponse(ctx context.Context, formID, responseID uuid.UUID) (*ResponseInFull, error) {
	return into[ResponseInFull](ctx, c, http.MethodGet, responsePath(formID, responseID, ""), nil, nil)
}

// Answer reads the answer to the question with a key into out. It's false when
// the question isn't there or wasn't answered.
func (r *ResponseInFull) Answer(key string, out any) (bool, error) {
	for _, page := range r.Asked.Pages {
		for i := range page.Questions {
			raw, answered := r.Answers[page.Questions[i].ID]
			if page.Questions[i].Key == key && answered {
				return true, json.Unmarshal(raw, out)
			}
		}
	}
	return false, nil
}

// CorrectResponse changes what someone answered. Send all the answers. What
// was there before is kept, and whoever answered sees that it was changed.
func (c *Client) CorrectResponse(ctx context.Context, formID, responseID uuid.UUID, answers Answers) (*ReceivedResponse, error) {
	return into[ReceivedResponse](ctx, c, http.MethodPut, responsePath(formID, responseID, "/answers"), nil, map[string]Answers{"answers": answers})
}

func (c *Client) ListCorrections(ctx context.Context, formID, responseID uuid.UUID) ([]Correction, error) {
	return listOf[Correction](ctx, c, http.MethodGet, responsePath(formID, responseID, "/corrections"), nil, nil)
}

// SetResponseTags gives a response these tags and no others.
func (c *Client) SetResponseTags(ctx context.Context, formID, responseID uuid.UUID, tags ...TagRef) (*ReceivedResponse, error) {
	return into[ReceivedResponse](ctx, c, http.MethodPut, responsePath(formID, responseID, "/tags"), nil, tagsRequest{tags})
}

// DeleteResponse erases a response at once. It can't be undone.
func (c *Client) DeleteResponse(ctx context.Context, formID, responseID uuid.UUID) error {
	return c.run(ctx, http.MethodDelete, responsePath(formID, responseID, ""))
}

// GetResults is the responses put together.
func (c *Client) GetResults(ctx context.Context, formID uuid.UUID, f ResponseFilter) (*FormResults, error) {
	return into[FormResults](ctx, c, http.MethodGet, formPath(formID, "/results"), f.query(), nil)
}

// ExportResponses writes the responses to w as CSV.
func (c *Client) ExportResponses(ctx context.Context, formID uuid.UUID, f ResponseFilter, w io.Writer) error {
	file, err := c.call(ctx, http.MethodGet, formPath(formID, "/responses.csv"), f.query(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	_, err = io.Copy(w, file)
	return err
}

// GetFile says where to read a file someone answered with, for 10 minutes.
func (c *Client) GetFile(ctx context.Context, formID, fileID uuid.UUID) (*FileDownload, error) {
	return into[FileDownload](ctx, c, http.MethodGet, formPath(formID, "/files/"+fileID.String()), nil, nil)
}
