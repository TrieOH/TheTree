import { errorTexts, type ErrorTexts } from "@gen/errors";
import type { RuleTexts } from "@gen/forms";

/** What to say about each error of the API. A page can say it in its own words. */
const texts: ErrorTexts = {
  // Who is asking.
  "insufficient-role": "Sua permissão nesta carteira não inclui essa ação.",
  "email-not-verified": "Confirme o seu e-mail antes de continuar.",
  "legal-acceptance-overdue":
    "Aceite os termos que já estão em vigor para continuar.",
  unauthenticated: "Sua sessão terminou. Entre de novo.",
  "token-expired": "Sua sessão terminou. Entre de novo.",
  "invalid-token": "Sua sessão terminou. Entre de novo.",
  "rate-limited":
    "Foram muitos pedidos seguidos. Espere um pouco e tente de novo.",

  // The account.
  "account-in-use":
    "Algo começou agora e precisa terminar antes. Veja o que falta e tente de novo.",
  "account-not-closed":
    "A conta não foi encerrada e tudo continua como estava. Tente de novo.",
  "identity-unavailable":
    "O serviço de contas não respondeu. Nada mudou. Tente de novo em alguns minutos.",

  // Organizations and their people.
  "org-slug-taken": "Este identificador já está em uso.",
  "organization-deleted": "Esta organização foi excluída.",
  "not-org-member": "Essa pessoa não faz parte da organização.",
  "owner-cant-leave": "Transfira a organização antes de sair dela.",
  "remove-org-owner": "Quem é dono da organização não pode ser removido.",
  "remove-self-from-org": "Para sair da organização, use a opção de sair.",
  "invitation-pending": "Essa pessoa já tem um convite esperando resposta.",
  "too-many-invitations": "Já foram 20 convites hoje. Tente de novo amanhã.",

  // Wallets.
  "personal-wallet-taken": "Você já tem uma carteira com esse nome.",
  "org-wallet-name-taken": "A organização já tem uma carteira com esse nome.",
  "wallet-deleted": "Esta carteira foi excluída.",
  "fee-needs-collector":
    "Para cobrar uma taxa, a carteira precisa de um app próprio no provedor. Deixe a taxa em 0 ou cadastre o seu antes.",
  "payments-in-progress":
    "Um pagamento ou uma devolução começou agora. Espere terminar e tente de novo.",
  "transfer-pending":
    "Já existe uma oferta esperando resposta. Retire ela antes.",
  "transfer-to-self": "Isso já é de quem você escolheu.",
  "webhook-url-not-allowed":
    "Esse endereço não pode ser usado. Use um endereço público com https.",

  // The app at the provider, and who sells through it.
  "collector-credentials":
    "O provedor não reconhece esse client ID com essa chave. Copie os dois de novo da página do app.",
  "collector-exists": "Esta carteira já tem esse app. Edite o que já existe.",
  "collector-enabled":
    "Outro app foi ativado agora mesmo. Confira a lista antes de escolher.",
  "collector-key-mode":
    "Uma chave de teste está no lugar de uma real, ou o contrário.",
  "collector-needed":
    "Esta carteira ainda não tem um app no provedor para conectar vendedores.",
  "sandbox-keys-needed":
    "O app desta carteira ainda não tem as chaves do modo sandbox.",
  "unsupported-provider": "O Payssage não aceita esse provedor.",
  "provider-unauthorized": "O provedor não aceitou essas credenciais.",
  "provider-rejected": "O provedor recusou o pedido.",
  "provider-unavailable":
    "O provedor não respondeu. Tente de novo em alguns minutos.",
  "provider-request-failed":
    "O provedor não respondeu. Tente de novo em alguns minutos.",
  "provider-rate-limited":
    "O provedor pediu para esperar. Tente de novo em alguns minutos.",
  "seller-revoked":
    "O vendedor se desconectou, então isso só dá para fazer no site do provedor.",

  "provider-conflict":
    "O provedor já tem outro pedido como este. Espere um pouco e confira.",
  "provider-mismatch": "Isso é de outro provedor.",
  "provider-not-found": "O provedor não encontrou este pagamento.",
  "invalid-provider-data": "Os dados para o provedor não foram aceitos.",
  "invalid-flow": "Essa forma de conectar não existe.",
  "seller-flow-needs-wallet": "Escolha a carteira antes de conectar.",
  "seller-connected": "Este vendedor já está conectado a esta carteira.",
  "seller-has-another-account":
    "Essa é outra conta do provedor. Entre com a mesma que já estava conectada.",
  "seller-not-connected":
    "O vendedor não está conectado ao app que a carteira usa agora. Conecte de novo.",
  "seller-reconnect-required":
    "O acesso ao vendedor venceu. Ele precisa se conectar de novo.",
  "seller-revoked-checkout":
    "O vendedor se desconectou e não pode receber pagamentos.",
  "seller-paused": "Este vendedor está pausado e não recebe novos pagamentos.",
  "seller-not-in-wallet": "Este vendedor não é desta carteira.",
  "seller-provider-mismatch": "Este vendedor está em outro provedor.",

  // Payments.
  "deadline-in-the-past": "O prazo para pagar já passou.",
  "donations-off": "Esta carteira não aceita doações.",
  "external-id-in-use":
    "Já existe um pagamento com esse ID de pedido e outros dados.",
  "method-not-available": "O vendedor não pode receber desta forma.",
  "no-installments": "O provedor não aceita parcelas.",
  "too-many-cards":
    "Foram muitos cartões recusados neste pedido. Tente de novo amanhã.",
  "no-transaction-to-cancel":
    "O provedor não tem este pagamento, então não há o que cancelar.",
  "no-transaction-to-refund":
    "O provedor não tem este pagamento, então não há o que devolver.",
  "refund-key-reused": "Esta devolução já foi pedida. Reabra e confira.",
  "intent-status": "A situação deste pagamento não permite mais isso.",
  "refund-in-progress":
    "Já há uma devolução em andamento neste pagamento. Espere ela terminar.",
  "refund-too-much": "O valor é maior do que ainda dá para devolver.",
  "refund-item": "Algum item já foi devolvido. Reabra o pagamento e confira.",
  "test-mode-only":
    "O servidor do Payssage não está em Test Mode, então não dá para simular.",
  "invalid-metadata": "O metadata não foi aceito. Confira o JSON.",
};

/** The text of an error, or `general` when the API gave no reason we know. */
export const errorText = (error: unknown, general: string) =>
  errorTexts(texts, general)(error);

const number = (value: number) => value.toLocaleString("pt-BR");
/** What to say about a field that breaks a rule of the API. */
export const ruleTexts: RuleTexts = {
  required: "Preencha este campo.",
  tooShort: (min) => `Use pelo menos ${number(min)} caracteres.`,
  tooLong: (max) => `Use até ${number(max)} caracteres.`,
  tooSmall: (min) => `O mínimo é ${number(min)}.`,
  tooBig: (max) => `O máximo é ${number(max)}.`,
  tooFew: (min) => `Escolha pelo menos ${number(min)}.`,
  tooMany: (max) => `Escolha até ${number(max)}.`,
  invalid: "Confira este campo.",
};
