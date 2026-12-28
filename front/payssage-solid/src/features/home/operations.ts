export interface Operation {
  title: string;
  method: "POST" | "GET";
  path: string;
  description: string;
  auth: "user" | "wallet";
  status: number;
  body: string | null;
  response: unknown;
}
const pendingPix = {
  id: "019be452-135e-745c-ba42-f948338c009a",
  external_id: "order_42",
  amount_cents: 12500,
  currency: "BRL",
  method: "pix",
  status: "pending",
  sandbox: true,
};

export const routes = {
  createPix: {
    title: "Criar um Pix",
    method: "POST",
    path: "/wallets/{wallet_id}/intents",
    description:
      "Use um vendedor conectado à carteira sandbox e um documento de teste. O valor é em centavos. Use um external_id diferente para cada pedido.",
    auth: "wallet",
    status: 201,
    body: `{
    "method": "pix", "currency": "BRL",
    "amount_cents": 12500, "external_id": "order_42",
    "seller_id": "'"$SELLER_ID"'",
    "buyer": { "email": "dev@example.com", "document": "'"$DOC"'" }
  }`,
    response: pendingPix,
  },
  status: {
    title: "Consultar status",
    method: "GET",
    path: "/intents/{intent_id}",
    description:
      "Use o ID do intent retornado pelo checkout para consultar o status atual.",
    auth: "wallet",
    status: 200,
    body: null,
    response: pendingPix,
  },
  registerWebhook: {
    title: "Registrar webhook",
    method: "POST",
    path: "/wallets/{wallet_id}/webhooks/endpoints",
    description:
      "Informe a URL que vai receber os eventos da carteira. Guarde o segredo do endpoint no backend.",
    auth: "user",
    status: 201,
    body: `{
    "name": "Pedidos",
    "url": "'"$WEBHOOK_URL"'",
    "event_types": ["payment.*"]
  }`,
    response: {
      name: "Pedidos",
      url: "https://app.example.com/hooks/payssage",
      event_types: ["payment.*"],
    },
  },
  refund: {
    title: "Solicitar reembolso",
    method: "POST",
    path: "/intents/{intent_id}/refunds",
    description:
      "Use um pagamento aprovado e uma chave com permissão de reembolso. Você pode devolver um valor, itens ou o saldo restante.",
    auth: "wallet",
    status: 201,
    body: `{
    "amount_cents": 2500,
    "idempotency_key": "order_42_refund_1"
  }`,
    response: {
      amount_cents: 2500,
      status: "pending",
    },
  },
  connectSeller: {
    title: "Conectar vendedor",
    method: "POST",
    path: "/providers/{provider}/connect",
    description:
      "Direcione o vendedor ao login do provedor. A conexão é confirmada pelo webhook.",
    auth: "wallet",
    status: 200,
    body: `{
    "flow": "seller", "wallet_id": "'"$WALLET_ID"'",
    "final_redirect_url": "'"$REDIRECT_URL"'"
  }`,
    response: "https://example.com/oauth/demo",
  },
  order: {
    title: "Buscar pelo pedido",
    method: "GET",
    path: "/wallets/{wallet_id}/orders/{order_id}",
    description:
      "O order_id é o external_id que seu backend enviou no checkout.",
    auth: "wallet",
    status: 200,
    body: null,
    response: pendingPix,
  },
  history: {
    title: "Ver histórico",
    method: "GET",
    path: "/intents/{intent_id}/timeline",
    description:
      "Confira mudanças de status, reembolsos e disputas em ordem cronológica.",
    auth: "wallet",
    status: 200,
    body: null,
    response: {
      items: [
        {
          at: "2026-12-01T12:00:00Z",
          what: "created",
          status_detail: null,
          amount_cents: null,
          refund_id: null,
        },
      ],
    },
  },
  key: {
    title: "Gerar chave da carteira",
    method: "POST",
    path: "/wallets/{wallet_id}/keys",
    description:
      "Esta chave de exemplo não permite reembolsos. Guarde a chave no backend. Envie o valor no cabeçalho X-API-Key nas requisições da carteira.",
    auth: "user",
    status: 201,
    body: `{ "name": "app-sandbox", "can_refund": false }`,
    response: {
      name: "app-sandbox",
      can_refund: false,
      key: "[oculta]",
    },
  },
  resend: {
    title: "Reenviar webhook",
    method: "POST",
    path: "/webhooks/deliveries/{delivery_id}/resend",
    description:
      "O proprietário da carteira ou um admin da organização pode solicitar o reenvio. A nova entrega mantém o event_id.",
    auth: "user",
    status: 200,
    body: null,
    response: {
      status: "pending",
      attempts: 0,
    },
  },
} satisfies Record<string, Operation>;
export const operations: Operation[] = Object.values(routes);

export const webhook = {
  event_type: "payment.succeeded",
  event_id: "019be452-135e-745c-ba42-f948338c009b",
  intent_id: pendingPix.id,
  order_id: pendingPix.external_id,
  sandbox: true,
  provider: "mercadopago",
};
export function curlFor({ method, path, body, auth: credential }: Operation) {
  const url = path.replace(/\{(\w+)\}/g, (_, id) => "$" + id.toUpperCase());
  const auth = authHeader(credential);
  const args = [`curl -X ${method} "$BASE_URL${url}"`, `-H "${auth}"`];
  if (body) args.push(`-H "Content-Type: application/json"`, `-d '${body}'`);
  return args.join(" \\\n  ");
}

export function authHeader(credential: Operation["auth"]) {
  return credential === "user"
    ? "Authorization: Bearer $USER_TOKEN"
    : "X-API-Key: $WALLET_KEY";
}
const variables: Record<string, string> = {
  BASE_URL: "https://api.payssage.trieoh.com",
  WALLET_ID: "ID da carteira sandbox",
  WALLET_KEY: "Chave da carteira de teste",
  USER_TOKEN: "Token do IdentityX com acesso à carteira",
  SELLER_ID: "ID do vendedor conectado",
  DOC: "Documento do comprador de teste",
  INTENT_ID: "ID do intent",
  ORDER_ID: "external_id enviado no checkout",
  DELIVERY_ID: "ID da entrega do webhook",
  WEBHOOK_URL: "URL pública para os eventos",
  REDIRECT_URL: "URL de retorno após o login",
  PROVIDER: "mercadopago",
};
export function variablesFor(op: Operation) {
  const names = new Set(curlFor(op).match(/\$[A-Z_]+/g));
  return [...names]
    .map((key) => key + "  " + variables[key.slice(1)])
    .join("\n");
}
