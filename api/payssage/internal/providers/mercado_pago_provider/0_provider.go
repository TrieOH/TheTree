package mercado_pago_provider

import (
	"errors"
	"payssage/internal/config"
	"payssage/internal/seal"
	"payssage/ports"

	"github.com/TrieOH/ts/kit/errx"

	"resty.dev/v3"
)

var _ ports.PaymentAbstractionLayer = (*Provider)(nil)

type Provider struct {
	cfg        config.MercadoPagoConfig
	intents    ports.IntentRepo
	sellers    ports.SellerRepo
	httpClient *resty.Client
	vault      *seal.Vault
	sandbox    bool // which side of the sellers and payments it works on
}

func NewProvider(
	cfg config.MercadoPagoConfig,
	intents ports.IntentRepo,
	sellers ports.SellerRepo,
	httpClient *resty.Client,
	vault *seal.Vault,
	sandbox bool,
) *Provider {
	if cfg.MpAccessToken == "" {
		errx.Exit(errors.New("missing mercado pago access token"), "error creating mercado pago provider")
	}
	return &Provider{
		cfg:        cfg,
		intents:    intents,
		sellers:    sellers,
		httpClient: httpClient,
		vault:      vault,
		sandbox:    sandbox,
	}
}
