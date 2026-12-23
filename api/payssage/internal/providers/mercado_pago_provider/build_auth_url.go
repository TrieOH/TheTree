package mercado_pago_provider

import "net/url"

// BuildAuthURL returns the MercadoPago OAuth authorization URL using Payssage's
// configured callback URI (/providers/{provider}/callback), which MP validates
// again at code exchange.
func (p *Provider) BuildAuthURL(state string) string {
	params := url.Values{}
	params.Set("client_id", p.cfg.MpClientID)
	params.Set("response_type", "code")
	params.Set("platform_id", "mp")
	params.Set("state", state)
	params.Set("redirect_uri", p.cfg.MpRedirectURI)
	return "https://auth.mercadopago.com/authorization?" + params.Encode()
}
