package store

import (
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ServeStoreStream(w http.ResponseWriter, r *http.Request) {
	editionID, err := uuid.Parse(chi.URLParam(r, "edition_id"))
	if err != nil {
		http.Error(w, "invalid edition_id", http.StatusBadRequest)
		return
	}
	h.ops.ServeStream(w, r, editionID)
}
