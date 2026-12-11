package intents

import (
	"context"
	"encoding/json"

	"payssage/errs"
	"payssage/internal/openapi"
	"payssage/models"
)

type Handlers struct {
	ops *Operations
}

func NewHandlers(ops *Operations) *Handlers { return &Handlers{ops: ops} }

func (h *Handlers) Checkout(ctx context.Context, req openapi.CheckoutRequestObject) (openapi.CheckoutResponseObject, error) {
	checkoutData, err := json.Marshal(req.Body.CheckoutProviderData)
	if err != nil {
		return nil, errs.ErrInvalidCheckoutProviderData
	}
	var metadata json.RawMessage
	if req.Body.Metadata != nil {
		metadata, err = json.Marshal(req.Body.Metadata)
		if err != nil {
			return nil, errs.ErrInvalidMetadata
		}
	}
	intent, err := h.ops.Checkout(ctx, models.CreateIntentInput{
		WalletID:      req.WalletId,
		SellerID:      req.Body.SellerId,
		Currency:      req.Body.Currency,
		AmountCents:   req.Body.AmountCents,
		CheckoutData:  checkoutData,
		Metadata:      &metadata,
		ExternalID:    req.Body.ExternalId,
		ExternalGroup: req.Body.ExternalGroup,
	})
	if err != nil {
		return nil, err
	}
	return openapi.Checkout201JSONResponse(*intent), nil
}

func (h *Handlers) HardCreateIntent(ctx context.Context, req openapi.HardCreateIntentRequestObject) (openapi.HardCreateIntentResponseObject, error) {
	providerData, err := json.Marshal(req.Body.ProviderData)
	if err != nil {
		return nil, errs.ErrInvalidProviderData
	}
	var metadata json.RawMessage
	if req.Body.Metadata != nil {
		metadata, err = json.Marshal(req.Body.Metadata)
		if err != nil {
			return nil, errs.ErrInvalidMetadata
		}
	}
	sandbox := false
	if req.Body.Sandbox != nil {
		sandbox = *req.Body.Sandbox
	}
	intent, err := h.ops.HardCreate(ctx, models.HardCreateIntentInput{
		WalletID:      req.Body.WalletId,
		SellerID:      req.Body.SellerId,
		CollectorID:   req.Body.CollectorId,
		AmountCents:   req.Body.AmountCents,
		Currency:      req.Body.Currency,
		Sandbox:       sandbox,
		Provider:      req.Body.Provider,
		Status:        req.Body.Status,
		ProviderData:  providerData,
		Metadata:      &metadata,
		ExternalID:    req.Body.ExternalId,
		ExternalGroup: req.Body.ExternalGroup,
	})
	if err != nil {
		return nil, err
	}
	return openapi.HardCreateIntent201JSONResponse(*intent), nil
}
