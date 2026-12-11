package checkouts

import (
	"context"
	"net/http"

	idx "sdk/identityx"
	"univents/internal/openapi"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

// GetEditionMyTicket is the "what do I hold" read: the caller's active
// ticket for the edition (pending or confirmed registration + its ticket
// type), or `null` when they hold none — the front uses it to show
// upgrade options on the more expensive ticket types. Read-only; the
// upgrade itself is a follow-up.
func (h *Handlers) GetEditionMyTicket(ctx context.Context, req openapi.GetEditionMyTicketRequestObject) (openapi.GetEditionMyTicketResponseObject, error) {
	ident, err := idx.RequireIdentity(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.ops.MyTicket(ctx, req.EditionId, ident.Sub.ID)
	if err != nil {
		return nil, err
	}

	if res == nil {
		return noTicketResponse{}, nil
	}
	return openapi.GetEditionMyTicket200JSONResponse(openapi.MyTicket{
		RegistrationId: res.RegistrationID,
		Status:         openapi.MyTicketStatus(res.Status),
		TicketType:     res.TicketType,
	}), nil
}

// noTicketResponse is getEditionMyTicket's 200 with a null body. The spec
// declares it, but oapi-codegen's response is a plain struct that can't
// carry null.
type noTicketResponse struct{}

func (noTicketResponse) VisitGetEditionMyTicketResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, err := w.Write([]byte("null\n"))
	return err
}
