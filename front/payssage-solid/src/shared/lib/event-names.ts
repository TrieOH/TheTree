/** What Payssage tells the apps about, by the name it uses in webhooks. */
export const eventNames: Record<string, string> = {
  "payment.pending": "Aguardando pagamento",
  "payment.processing": "Pagamento em processamento",
  "payment.in_review": "Pagamento em análise",
  "payment.succeeded": "Pagamento aprovado",
  "payment.rejected": "Pagamento recusado",
  "payment.cancelled": "Pagamento cancelado",
  "payment.failed": "Pagamento com falha",
  "payment.refunded": "Pagamento devolvido",
  "payment.charged_back": "Pagamento estornado pelo banco",
  "refund.pending": "Devolução em andamento",
  "refund.succeeded": "Devolução concluída",
  "refund.failed": "Devolução com falha",
  "dispute.opened": "Disputa aberta",
  "dispute.won": "Disputa ganha",
  "dispute.lost": "Disputa perdida",
  "seller.signing_up": "Vendedor abrindo a conta",
  "seller.connected": "Vendedor conectado",
  "seller.blocked": "Vendedor impedido de vender",
  "seller.disconnected": "Vendedor desconectado",
  test: "Teste",
};
export const eventName = (type: string) => eventNames[type] ?? type;
