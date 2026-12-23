package ws

import (
	"net/http"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) ServeWS(w http.ResponseWriter, r *http.Request) {
	h.ops.ServeWS(w, r)
}
