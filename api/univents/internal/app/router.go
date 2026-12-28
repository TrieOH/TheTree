package app

import (
	"net/http"
	"univents/gen/server"

	"github.com/go-chi/chi/v5"
)

// mountRaw mounts the realtime routes outside the strict handler: the WS
// handshake cannot carry Authorization headers (uses a one-time query token),
// and SSE must stream without strict-server body buffering. Both are documented
// in the spec's description block, not as spec ops.
func mountRaw(r chi.Router, h *server.Server) {
	r.Get("/editions/{edition_id}/store/stream", h.ServeStoreStream)
	r.Handle("/ws", http.HandlerFunc(h.ServeWS))
}
