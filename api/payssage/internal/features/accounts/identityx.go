package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"payssage/errs"
	"payssage/ports"
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/backend/identityx"

	"resty.dev/v3"
)

// IdentityX asks for what its SDK doesn't have.
type IdentityX struct {
	Config identityx.Config
	HTTP   *resty.Client
}

var _ ports.AccountProvider = (*IdentityX)(nil)

func (c *IdentityX) Deactivate(ctx context.Context, session string) error {
	res, err := c.HTTP.R().SetContext(ctx).SetAuthToken(session).SetBody(struct{}{}).Post(c.Config.URL + "/auth/deactivate")
	if err != nil || res.StatusCode() >= http.StatusInternalServerError {
		return errs.ErrIdentityXUnavailable
	}
	if res.IsStatusFailure() {
		var problem struct{ Detail string }
		_ = json.Unmarshal(res.Bytes(), &problem)
		return &errs.AccountNotClosedError{Reason: problem.Detail}
	}
	return nil
}

func (c *IdentityX) DeactivatedAt(ctx context.Context, actorID uuid.UUID) (*time.Time, error) {
	var actor struct {
		DeactivatedAt *time.Time `json:"deactivated_at"`
	}
	res, err := c.HTTP.R().SetContext(ctx).SetHeader("X-API-Key", c.Config.APIKey).SetResult(&actor).
		Get(c.Config.URL + "/projects/" + c.Config.ProjectID.String() + "/actors/" + actorID.String())
	if err != nil || res.IsStatusFailure() {
		return nil, errs.ErrIdentityXUnavailable
	}
	return actor.DeactivatedAt, nil
}
