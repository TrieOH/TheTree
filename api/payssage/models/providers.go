package models

import "github.com/TrieOH/ts/kit/values"

// ProviderCapabilities are what a provider can do, so an app can ask instead
// of guessing.
type ProviderCapabilities struct {
	Provider       string          `json:"provider"`
	Methods        []PaymentMethod `json:"methods"`
	Installments   bool            `json:"installments"`
	PartialRefunds bool            `json:"partial_refunds"`
	// @ Whether the provider would let the wallet keep its cut on a refund. Payssage
	// @ always gives it back.
	CanKeepCutOnRefund bool `json:"can_keep_cut_on_refund"`
	// SellerSignsUp is a seller making a new account, with documents, instead
	// of only approving the connection of one they have.
	// @ The seller makes a new account, with documents, instead of approving one they
	// @ have.
	SellerSignsUp bool `json:"seller_signs_up"`
}

// ConnectStart is a seller about to connect.
type ConnectStart struct {
	State    string
	Account  string // the account they already started with, if any
	Business *SellerBusiness
}

// SellerBusiness is what the app knows about a seller, to fill in part of the
// provider's sign-up for them.
// @ What you know about the seller, to fill in part of the provider's sign-up.
// @ MercadoPago needs none.
type SellerBusiness struct {
	Type  string       `json:"type"           validate:"omitempty,oneof=person organization"`
	Name  string       `json:"name,omitempty" validate:"max=200"`
	Email values.Email `json:"email"          validate:"omitempty"`
	// @ The seller's website. It has to be a real one.
	URL values.URL `json:"url" validate:"omitempty"`
	// @ Merchant category code, 4 digits.
	Category string `json:"category" validate:"omitempty,len=4,numeric"` // merchant category code
}

// ProviderAccount is a seller's account as the provider tells it.
type ProviderAccount struct {
	ID        string
	Ready     bool // can be charged now
	Methods   []PaymentMethod
	PublicKey string
	// Credentials are sealed before they are saved.
	Credentials any
}
