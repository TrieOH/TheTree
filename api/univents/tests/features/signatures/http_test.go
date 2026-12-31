package signatures_test

import (
	"net/http"
	"net/url"
	"testing"

	"univents/internal/testsetup/api"
	"univents/models"
)

// fixture is an edition whose owner asked Ada to sign its certificates.
type fixture struct {
	*api.API

	owner   *api.Person
	edition *models.Edition
	request models.SignatureRequest
	token   string // in the email Ada got
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{API: api.New(t)}
	f.owner = f.Person()
	f.edition = f.Edition(f.owner, f.Event(f.owner))
	f.request = f.owner.Call(http.MethodPost, api.Path("editions", f.edition.ID, "/signature-requests"), api.Object{
		"signatory_name": "Ada", "signatory_email": "ada@example.com",
	}).Read[models.SignatureRequest](http.StatusCreated)
	f.token = f.mailed()
	return f
}

// mailed is the token in the link of the only email Ada has, which is then
// gone.
func (f *fixture) mailed() string {
	f.T.Helper()
	email := f.Mail.One(f.T)
	f.Mail.Clean(f.T)
	for _, link := range email.Links() {
		at, err := url.Parse(link)
		if err == nil && at.Query().Get("token") != "" && email.IsTo("ada@example.com") {
			return at.Query().Get("token")
		}
	}
	f.T.Fatalf("the email to %v has no token: %v", email.To, email.Links())
	return ""
}

// open is what whoever has the link does, without an account.
func (f *fixture) open(path, token string, body any) api.Answer {
	f.T.Helper()
	return f.Call(http.MethodPost, path+"?token="+url.QueryEscape(token), body)
}

func (f *fixture) sign(token string) api.Answer {
	f.T.Helper()
	return f.open("/signature-requests/fulfill", token, api.Object{"image_url": "https://x.test/ada.png"})
}

// Ada signs once, with the link she got, and can take it back with the one in
// the next email.
func TestSigningAndTakingItBack(t *testing.T) {
	f := newFixture(t)
	signature := f.sign(f.token).Read[models.Signature](http.StatusCreated)
	if signature.EditionID != f.edition.ID || signature.SignatoryName != "Ada" || signature.ImageURL != "https://x.test/ada.png" {
		t.Errorf("signed %+v", signature)
	}
	request := f.owner.Call(http.MethodGet, api.Path("signature-requests", f.request.ID, ""), nil).Read[models.SignatureRequest](http.StatusOK)
	if request.Status != models.SignatureRequestStatusCompleted || request.SignatureID == nil || *request.SignatureID != signature.ID {
		t.Errorf("the request is %+v, want it completed", request)
	}
	f.sign(f.token).Problem(http.StatusConflict, "signature-request-not-pending")
	list := f.owner.Call(http.MethodGet, api.Path("editions", f.edition.ID, "/signatures"), nil).Read[struct{ Items []models.Signature }](http.StatusOK).Items
	if len(list) != 1 || list[0].ID != signature.ID {
		t.Errorf("listed %+v", list)
	}

	f.open("/signatures/revoke", f.mailed(), nil).Is(http.StatusNoContent)
	f.owner.Call(http.MethodGet, api.Path("signatures", signature.ID, ""), nil).Problem(http.StatusNotFound, "not-found")
}

// The link stops working once the request is over.
func TestARequestThatIsOver(t *testing.T) {
	for name, over := range map[string]struct {
		end  func(*fixture)
		want models.SignatureRequestStatus
	}{
		"denied": {func(f *fixture) {
			f.open("/signature-requests/deny", f.token, api.Object{"reason": "not me"}).Is(http.StatusNoContent)
		}, models.SignatureRequestStatusCancelled},
		"cancelled": {func(f *fixture) {
			f.owner.Call(http.MethodPost, api.Path("signature-requests", f.request.ID, "/cancel"), api.Object{}).Is(http.StatusNoContent)
		}, models.SignatureRequestStatusCancelled},
		"late": {func(f *fixture) {
			f.Exec(`UPDATE signature_requests SET expires_at = now() - interval '1 minute'`)
		}, models.SignatureRequestStatusExpired},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			over.end(f)
			f.sign(f.token).Problem(http.StatusConflict, "signature-request-not-pending")
			list := f.owner.Call(http.MethodGet, api.Path("editions", f.edition.ID, "/signature-requests"), nil).Read[struct{ Items []models.SignatureRequest }](http.StatusOK).Items
			if len(list) != 1 || list[0].Status != over.want {
				t.Errorf("listed %+v, want one %s", list, over.want)
			}
		})
	}
}

func TestSignaturesThatAreRefused(t *testing.T) {
	f := newFixture(t)
	f.Person().Call(http.MethodPost, api.Path("signature-requests", f.request.ID, "/cancel"), api.Object{}).Problem(http.StatusForbidden, "insufficient-role")
	f.sign("not-a-token").Problem(http.StatusForbidden, "invalid-signature-token")
	f.open("/signatures/revoke", f.token, nil).Problem(http.StatusNotFound, "not-found") // it's one to sign
}
