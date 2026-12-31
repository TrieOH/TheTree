package signatures_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"testing"
	"uuid"

	"univents/gen/errs"
	signatures "univents/internal/features/signatures"
	"univents/internal/testsetup"
	"univents/models"

	libauthz "github.com/TrieOH/ts/kit/authz"
	"github.com/TrieOH/ts/kit/email"
	"github.com/ovechkin-dm/mockio/v2/matchers"
	"github.com/ovechkin-dm/mockio/v2/mock"
)

// fixture is an edition whose owner asks for signatures by email.
type fixture struct {
	*testsetup.World

	ops     *signatures.Operations
	event   *models.Event
	edition *models.Edition
	sent    matchers.ArgumentCaptor[email.Message]
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	w := testsetup.New(t)
	fx := fixture{World: w, event: w.Event(), sent: mock.Captor[email.Message]()}
	fx.edition = w.Edition(fx.event)
	sender := mock.Mock[signatures.EmailSender](mock.NewMockController(t))
	_ = mock.When(sender.Send(mock.AnyContext(), fx.sent.Capture())).ThenReturn(nil)
	fx.ops = signatures.New(signatures.Deps{DB: w.DB, Email: sender, HmacSecret: testsetup.HmacSecret, AppURL: testsetup.AppURL, Authz: w.Authz})
	return fx
}

func (fx fixture) request(t *testing.T) *models.SignatureRequest {
	t.Helper()
	owner := fx.event.OwnerID
	request, err := fx.ops.CreateSignatureRequest(testsetup.As(owner), testsetup.Person(owner), models.CreateSignatureRequestInput{
		EditionID: fx.edition.ID, SignatoryName: "Ada", SignatoryEmail: "ada@example.com",
	})
	if err != nil {
		t.Fatalf("CreateSignatureRequest: %v", err)
	}
	return request
}

var tokenLink = regexp.MustCompile(`token=([\w.-]+)`)

// mailedToken is the token in the link of the last email sent.
func (fx fixture) mailedToken(t *testing.T) string {
	t.Helper()
	mails := fx.sent.Values()
	if len(mails) == 0 {
		t.Fatal("no email sent")
	}
	last := mails[len(mails)-1]
	m := tokenLink.FindStringSubmatch(last.Body)
	if m == nil || !slices.Equal(last.To, []string{"ada@example.com"}) {
		t.Fatalf("mail to %v has no token:\n%s", last.To, last.Body)
	}
	return m[1]
}

// TestSignature_RequestFulfillRevoke pins the whole exchange by email: the
// signatory gets a link, signs through it once, and can revoke the signature
// through the confirmation's own link.
func TestSignature_RequestFulfillRevoke(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	request := fx.request(t)
	token := fx.mailedToken(t)

	signature, err := fx.ops.FulfillSignatureRequest(ctx, token, "https://x.test/ada.png")
	if err != nil {
		t.Fatalf("FulfillSignatureRequest: %v", err)
	}
	if signature.EditionID != fx.edition.ID || signature.SignatoryName != "Ada" || signature.ImageURL != "https://x.test/ada.png" {
		t.Fatalf("signature = %+v, want what was asked for and signed", signature)
	}
	request, err = fx.ops.GetSignatureRequest(ctx, request.ID)
	if err != nil {
		t.Fatalf("GetSignatureRequest: %v", err)
	}
	if request.Status != models.SignatureRequestStatusCompleted || request.SignatureID == nil || *request.SignatureID != signature.ID {
		t.Fatalf("request = %+v, want it completed with the signature", request)
	}
	_, err = fx.ops.FulfillSignatureRequest(ctx, token, "https://x.test/again.png")
	if !errors.Is(err, errs.ErrSignatureRequestNotPending) {
		t.Fatalf("signing twice: err = %v, want request-not-pending", err)
	}

	list, err := fx.ops.ListEditionSignatures(ctx, fx.edition.ID)
	if err != nil || len(list) != 1 || list[0].ID != signature.ID {
		t.Fatalf("signatures = %+v (%v), want the one", list, err)
	}
	err = fx.ops.RevokeSignature(ctx, fx.mailedToken(t))
	if err != nil {
		t.Fatalf("RevokeSignature: %v", err)
	}
	_, err = fx.ops.GetSignature(ctx, signature.ID)
	if !errors.Is(err, errs.ErrSignatureNotFound) {
		t.Fatalf("after revoking: err = %v, want signature-not-found", err)
	}
}

// TestSignatureRequest_Closed pins that a link stops working when its request
// was denied, cancelled, or left past its time.
func TestSignatureRequest_Closed(t *testing.T) {
	for name, tc := range map[string]struct {
		end    func(fixture, *models.SignatureRequest, string) error
		status models.SignatureRequestStatus
	}{
		"denied": {func(fx fixture, _ *models.SignatureRequest, token string) error {
			return fx.ops.DenySignatureRequest(context.Background(), token, new("not me"))
		}, models.SignatureRequestStatusCancelled},
		"cancelled": {func(fx fixture, request *models.SignatureRequest, _ string) error {
			return fx.ops.CancelSignatureRequest(testsetup.As(fx.event.OwnerID), request.ID, nil)
		}, models.SignatureRequestStatusCancelled},
		"expired": {func(fx fixture, _ *models.SignatureRequest, _ string) error {
			fx.Exec("UPDATE signature_requests SET expires_at = now() - interval '1 minute'")
			return nil
		}, models.SignatureRequestStatusExpired},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newFixture(t)
			request := fx.request(t)
			token := fx.mailedToken(t)
			err := tc.end(fx, request, token)
			if err != nil {
				t.Fatalf("end: %v", err)
			}

			_, err = fx.ops.FulfillSignatureRequest(context.Background(), token, "https://x.test/ada.png")
			if !errors.Is(err, errs.ErrSignatureRequestNotPending) {
				t.Fatalf("signing: err = %v, want request-not-pending", err)
			}
			list, err := fx.ops.ListEditionSignatureRequests(context.Background(), fx.edition.ID)
			if err != nil || len(list) != 1 || list[0].Status != tc.status {
				t.Fatalf("requests = %+v (%v), want one %s", list, err, tc.status)
			}
		})
	}
}

func TestSignatures_Refused(t *testing.T) {
	fx := newFixture(t)
	request := fx.request(t)
	stranger := testsetup.As(uuid.New())

	err := fx.ops.CancelSignatureRequest(stranger, request.ID, nil)
	if !errors.Is(err, libauthz.ErrInsufficientRole) {
		t.Errorf("a stranger cancels: err = %v, want insufficient role", err)
	}
	_, err = fx.ops.FulfillSignatureRequest(context.Background(), "not-a-token", "https://x.test/ada.png")
	if !errors.Is(err, errs.ErrInvalidSignatureToken) {
		t.Errorf("a made-up token signs: err = %v, want invalid token", err)
	}
	// The link of a request isn't one to revoke a signature with.
	err = fx.ops.RevokeSignature(context.Background(), fx.mailedToken(t))
	if err == nil {
		t.Error("a request's token revoked a signature")
	}
}
