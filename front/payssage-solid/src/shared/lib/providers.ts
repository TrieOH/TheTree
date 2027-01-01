const names: Partial<Record<string, string>> = {
  mercadopago: "Mercado Pago",
  stripe: "Stripe",
};
export const providerName = (provider: string) => names[provider] ?? provider;
