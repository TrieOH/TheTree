package mercado_pago_provider

import "net/url"

// authURL returns the MercadoPago OAuth authorization URL using Payssage's
// configured callback URI (/providers/{provider}/callback), which MP validates
// again at code exchange.
func (p *Provider) authURL(state string) string {
	params := url.Values{}
	params.Set("client_id", p.app.ClientID)
	params.Set("response_type", "code")
	params.Set("platform_id", "mp")
	params.Set("state", state)
	params.Set("redirect_uri", p.RedirectURL)
	return p.AuthURL + "/authorization?" + params.Encode()
}
