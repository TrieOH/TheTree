package signatures

import (
	"context"
	"fmt"
	"lib/crypto"
	"time"
	"univents/assets"
	"univents/errs"
	"univents/internal/authz"
	"univents/internal/sqlc"
	"univents/models"
	"uuid"

	"github.com/TrieOH/ts/kit/values"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	"github.com/golang-jwt/jwt/v5"
)

type EmailSender interface {
	Send(ctx context.Context, msg email.Message) error
}

type Deps struct {
	DB         *sqlc.DB
	Email      EmailSender
	HmacSecret string
	AppURL     string
	Authz      *authz.Service
}

type Operations struct{ Deps }

func New(d Deps) *Operations { return &Operations{Deps: d} }

// request is a signature request, once the ones past their time have expired:
// nothing else expires them.
func (o *Operations) request(ctx context.Context, id uuid.UUID) (*models.SignatureRequest, error) {
	err := o.DB.ExpireStaleSignatureRequests(ctx)
	if err != nil {
		return nil, err
	}
	return o.DB.GetSignatureRequestByID(ctx, id)
}

// requestOf is the pending request that the link in an email is about.
func (o *Operations) requestOf(ctx context.Context, token string) (*models.SignatureRequest, error) {
	var claims models.SignatureRequestClaims
	_, err := crypto.ParseHMACJWT(token, &claims, []byte(o.HmacSecret))
	if err != nil {
		return nil, errs.ErrInvalidSignatureToken
	}
	request, err := o.request(ctx, claims.RequestID)
	if err != nil {
		return nil, err
	}
	if request.Status != models.SignatureRequestStatusPending {
		return nil, errs.ErrSignatureRequestNotPending
	}
	if request.EditionID != claims.EditionID {
		return nil, errs.ErrTokenRequestEditionMismatch
	}
	return request, nil
}

func (o *Operations) CancelSignatureRequest(ctx context.Context, requestID uuid.UUID, reason *string) error {
	request, err := o.request(ctx, requestID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, request.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	if request.Status != models.SignatureRequestStatusPending {
		return errs.ErrSignatureRequestNotPending
	}

	return o.DB.CancelSignatureRequest(ctx, sqlc.CancelSignatureRequestParams{ID: requestID, StatusReason: reason})
}

func (o *Operations) CreateSignature(ctx context.Context, caller *idx.Identity, payload models.AddSignatureInput) (*models.Signature, error) {
	_, err := o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	sig, err := o.DB.CreateSignature(ctx, sqlc.CreateSignatureParams{
		EditionID:       payload.EditionID,
		CreatedBy:       caller.Sub.ID,
		SignatoryName:   payload.SignatoryName,
		SignatoryTitle:  payload.SignatoryTitle,
		SignatoryEmail:  (*string)(payload.SignatoryEmail),
		SignatoryUserID: payload.SignatoryUserID,
		ImageUrl:        string(payload.ImageURL),
	})
	if err != nil {
		return nil, err
	}

	o.sendConfirmationEmail(ctx, sig)

	return sig, nil
}

func (o *Operations) CreateSignatureRequest(ctx context.Context, caller *idx.Identity, payload models.CreateSignatureRequestInput) (*models.SignatureRequest, error) {
	edition, err := o.Authz.Edition(ctx, payload.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return nil, err
	}

	expiresInDays := 7
	if payload.ExpiresInDays != nil {
		expiresInDays = *payload.ExpiresInDays
	}
	expiresAt := time.Now().Add(time.Duration(expiresInDays) * 24 * time.Hour)
	request, err := o.DB.CreateSignatureRequest(ctx, sqlc.CreateSignatureRequestParams{
		EditionID:       payload.EditionID,
		CreatedBy:       caller.Sub.ID,
		SignatoryName:   payload.SignatoryName,
		SignatoryTitle:  payload.SignatoryTitle,
		SignatoryEmail:  (*string)(&payload.SignatoryEmail),
		SignatoryUserID: payload.SignatoryUserID,
		IdempotencyKey:  uuid.New(),
		ExpiresAt:       expiresAt,
	})
	if err != nil {
		return nil, err
	}

	event, err := o.DB.GetEventByID(ctx, edition.EventID)
	if err != nil {
		return nil, err
	}

	token, err := crypto.SignHMACJWT(models.SignatureRequestClaims{
		RequestID: request.ID,
		EditionID: payload.EditionID,
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}, []byte(o.HmacSecret))
	if err != nil {
		return nil, fmt.Errorf("failed to encode signature token: %w", err)
	}

	link := fmt.Sprintf("%s/signature-requests/fulfill?token=%s", o.AppURL, token)
	body, err := assets.Emails.Render("request_signature.html", assets.RequestSignatureEmailData{
		SignatoryName: payload.SignatoryName,
		EventName:     event.FullName,
		EditionName:   edition.Name,
		Link:          link,
		ExpiresInDays: expiresInDays,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to render email: %w", err)
	}

	err = o.Email.Send(ctx, email.Message{
		To:      []string{string(payload.SignatoryEmail)},
		Subject: fmt.Sprintf("Signature request for %s — %s", event.FullName, edition.Name),
		Body:    body,
		HTML:    true,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send signature request email", telemetry.Err(err))
	}

	return request, nil
}

func (o *Operations) DeleteSignature(ctx context.Context, signatureID uuid.UUID) error {
	existing, err := o.DB.GetSignatureByID(ctx, signatureID)
	if err != nil {
		return err
	}

	_, err = o.Authz.Edition(ctx, existing.EditionID, models.EventMemberRoleAdmin)
	if err != nil {
		return err
	}

	return o.DB.DeleteSignature(ctx, signatureID)
}

func (o *Operations) DenySignatureRequest(ctx context.Context, token string, reason *string) error {
	request, err := o.requestOf(ctx, token)
	if err != nil {
		return err
	}

	return o.DB.CancelSignatureRequest(ctx, sqlc.CancelSignatureRequestParams{ID: request.ID, StatusReason: reason})
}

func (o *Operations) FulfillSignatureRequest(ctx context.Context, token string, imageURL values.Image) (*models.Signature, error) {
	request, err := o.requestOf(ctx, token)
	if err != nil {
		return nil, err
	}

	sig, err := o.DB.CreateSignature(ctx, sqlc.CreateSignatureParams{
		EditionID:       request.EditionID,
		CreatedBy:       request.CreatedBy,
		SignatoryName:   request.SignatoryName,
		SignatoryTitle:  request.SignatoryTitle,
		SignatoryEmail:  request.SignatoryEmail,
		SignatoryUserID: request.SignatoryUserID,
		ImageUrl:        string(imageURL),
	})
	if err != nil {
		return nil, err
	}

	err = o.DB.CompleteSignatureRequest(ctx, sqlc.CompleteSignatureRequestParams{ID: request.ID, SignatureID: &sig.ID})
	if err != nil {
		return nil, err
	}

	o.sendConfirmationEmail(ctx, sig)

	return sig, nil
}

func (o *Operations) GetSignature(ctx context.Context, signatureID uuid.UUID) (*models.Signature, error) {
	return o.DB.GetSignatureByID(ctx, signatureID)
}

func (o *Operations) GetSignatureRequest(ctx context.Context, requestID uuid.UUID) (*models.SignatureRequest, error) {
	return o.request(ctx, requestID)
}

func (o *Operations) ListEditionSignatures(ctx context.Context, editionID uuid.UUID) ([]models.Signature, error) {
	return o.DB.ListSignaturesByEdition(ctx, editionID)
}

func (o *Operations) ListEditionSignatureRequests(ctx context.Context, editionID uuid.UUID) ([]models.SignatureRequest, error) {
	err := o.DB.ExpireStaleSignatureRequests(ctx)
	if err != nil {
		return nil, err
	}
	return o.DB.ListSignatureRequestsByEdition(ctx, editionID)
}

func (o *Operations) RevokeSignature(ctx context.Context, token string) error {
	var claims models.SignatureRevocationClaims
	_, err := crypto.ParseHMACJWT(token, &claims, []byte(o.HmacSecret))
	if err != nil {
		return errs.ErrInvalidSignatureToken
	}

	sig, err := o.DB.GetSignatureByID(ctx, claims.SignatureID)
	if err != nil {
		return err
	}
	if sig.EditionID != claims.EditionID {
		return errs.ErrTokenSignatureEditionMismatch
	}

	return o.DB.DeleteSignature(ctx, sig.ID)
}

func (o *Operations) sendConfirmationEmail(ctx context.Context, sig *models.Signature) {
	if sig.SignatoryEmail == nil {
		return
	}

	edition, err := o.DB.GetEditionByID(ctx, sig.EditionID)
	if err != nil {
		return
	}

	event, err := o.DB.GetEventByID(ctx, edition.EventID)
	if err != nil {
		return
	}

	token, err := crypto.SignHMACJWT(models.SignatureRevocationClaims{
		SignatureID: sig.ID,
		EditionID:   sig.EditionID,
		IssuedAt:    jwt.NewNumericDate(time.Now()),
	}, []byte(o.HmacSecret))
	if err != nil {
		return
	}

	revokeLink := fmt.Sprintf("%s/signatures/revoke?token=%s", o.AppURL, token)
	body, err := assets.Emails.Render("signature_created.html", assets.SignatureCreatedEmailData{
		SignatoryName: sig.SignatoryName,
		EventName:     event.FullName,
		EditionName:   edition.Name,
		RevokeLink:    revokeLink,
	})
	if err != nil {
		return
	}

	err = o.Email.Send(ctx, email.Message{
		To:      []string{*sig.SignatoryEmail},
		Subject: fmt.Sprintf("Your signature for %s — %s", event.FullName, edition.Name),
		Body:    body,
		HTML:    true,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send signature confirmation email", telemetry.Err(err))
	}
}
