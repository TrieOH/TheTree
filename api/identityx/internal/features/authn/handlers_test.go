package authn

import (
	"context"
	"testing"

	"IdentityX/internal/openapi"
)

func TestPostRegisterForwardsAcceptedTos(t *testing.T) {
	f, project := newTosFixture(t, 1)
	h := NewHandlers(f.ops)

	accepted := new(true)
	_, err := h.PostRegister(context.Background(), openapi.PostRegisterRequestObject{
		Params: openapi.PostRegisterParams{ProjectId: &project.ID},
		Body: &openapi.RegisterRequest{
			Email:       "user@example.com",
			Password:    "S3curePassw0rd!",
			AcceptedTos: accepted,
		},
	})
	if err != nil {
		t.Fatalf("register with accepted_tos=true: %v", err)
	}
}
