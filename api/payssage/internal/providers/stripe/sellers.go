package stripe

import (
	"context"
	"net/http"
	"net/url"
	"payssage/models"
)

type account struct {
	ID             string            `json:"id"`
	ChargesEnabled bool              `json:"charges_enabled"`
	Capabilities   map[string]string `json:"capabilities"`
}

// seller is what the account can do. Pix has to be on in the seller's own
// account.
func (a *account) seller() models.ProviderAccount {
	out := models.ProviderAccount{ID: a.ID, Ready: a.ChargesEnabled, Methods: []models.PaymentMethod{}}
	if a.Capabilities["card_payments"] == "active" {
		out.Methods = append(out.Methods, models.PaymentMethodCard)
	}
	if a.Capabilities["pix_payments"] == "active" {
		out.Methods = append(out.Methods, models.PaymentMethodPix)
	}
	return out
}

// StartConnect makes the seller's account, filled in with what the app knows,
// and returns Stripe's own sign-up page. A seller who left halfway goes on
// with the same account.
func (p *Provider) StartConnect(ctx context.Context, start models.ConnectStart) (page string, made *models.ProviderAccount, err error) {
	accountID := start.Account
	if accountID == "" {
		var a account
		err = p.call(ctx, request{method: http.MethodPost, url: p.APIURL + "/v1/accounts", key: start.State, params: newAccount(start.Business)}, &a)
		if err != nil {
			return "", nil, err
		}
		accountID, made = a.ID, p.saved(&a)
	}
	var link struct {
		URL string `json:"url"`
	}
	back := p.ReturnURL + "?state=" + url.QueryEscape(start.State)
	err = p.call(ctx, request{method: http.MethodPost, url: p.APIURL + "/v1/account_links", params: url.Values{
		"account": {accountID}, "type": {"account_onboarding"}, "return_url": {back}, "refresh_url": {back},
	}}, &link)
	return link.URL, made, err
}

// saved is an account with what Payssage keeps of it. There's no token: the
// platform's own key charges on the account.
func (p *Provider) saved(a *account) *models.ProviderAccount {
	seller := a.seller()
	seller.PublicKey, seller.Credentials = p.app.PublicKey, map[string]string{"account": a.ID}
	return &seller
}

// newAccount is a full Stripe account: Stripe asks for the documents, covers
// losses, and charges its fees to the seller.
func newAccount(b *models.SellerBusiness) url.Values {
	params := url.Values{
		"country":                                {"BR"},
		"controller[stripe_dashboard][type]":     {"full"},
		"controller[fees][payer]":                {"account"},
		"controller[losses][payments]":           {"stripe"},
		"controller[requirement_collection]":     {"stripe"},
		"capabilities[card_payments][requested]": {"true"},
		"capabilities[pix_payments][requested]":  {"true"},
		"capabilities[transfers][requested]":     {"true"},
	}
	if b == nil {
		return params
	}
	kind := map[string]string{"person": "individual", "organization": "company"}[b.Type]
	for name, value := range map[string]string{
		"business_type": kind, "email": string(b.Email), "business_profile[name]": b.Name, "business_profile[url]": string(b.URL), "business_profile[mcc]": b.Category,
	} {
		if value != "" {
			params.Set(name, value)
		}
	}
	return params
}

// FinishConnect reads the account once the seller is back. They may not have
// finished: account.updated tells when they can sell.
func (p *Provider) FinishConnect(ctx context.Context, _, accountID string) (*models.ProviderAccount, error) {
	var a account
	err := p.call(ctx, request{method: http.MethodGet, url: p.APIURL + "/v1/accounts/" + url.PathEscape(accountID)}, &a)
	if err != nil {
		return nil, err
	}
	return p.saved(&a), nil
}

func (p *Provider) Disconnect(ctx context.Context, seller *models.Seller) error {
	return p.call(ctx, request{method: http.MethodPost, url: p.ConnectURL + "/oauth/deauthorize", params: url.Values{
		"client_id": {p.app.ClientID}, "stripe_user_id": {seller.ProviderUserID},
	}}, &struct{}{})
}
