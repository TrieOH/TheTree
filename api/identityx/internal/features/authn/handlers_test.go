package authn

import (
	"context"
	"testing"
	"uuid"

	"IdentityX/internal/openapi"
	"IdentityX/models"

	"github.com/ovechkin-dm/mockio/v2/mock"
)

func TestPostRegisterForwardsAcceptedTos(t *testing.T) {
	ctrl := mock.NewMockController(t)
	projectID := uuid.New()
	current := &models.TermsOfService{ID: uuid.New(), ProjectID: projectID, Version: 1, Content: "terms v1"}
	ops, _ := stubRegisterTos(t, ctrl, projectID, current)
	h := NewHandlers(ops, nil)

	accepted := true
	_, err := h.PostRegister(context.Background(), openapi.PostRegisterRequestObject{
		Params: openapi.PostRegisterParams{ProjectId: &projectID},
		Body: &openapi.RegisterRequest{
			Email:       "user@example.com",
			Password:    "S3curePassw0rd!",
			AcceptedTos: &accepted,
		},
	})
	if err != nil {
		t.Fatalf("register with accepted_tos=true: %v", err)
	}
}
