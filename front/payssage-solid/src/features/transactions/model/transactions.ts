import type {
  IntentStatus,
  IntentStatusDetail,
  PaymentMethod,
} from "@trieoh/payssage-api/schemas";
import type { DateRange } from "@trieoh/ui-solid";
import { shortId } from "@/shared/lib/text";

export const statuses: Record<IntentStatus, string> = {
  pending: "Pendente",
  processing: "Processando",
  in_review: "Em análise",
  succeeded: "Aprovado",
  cancelled: "Cancelado",
  rejected: "Recusado",
  failed: "Falhou",
  refunded: "Devolvido",
  charged_back: "Estornado pelo banco",
};
export const methods: Record<PaymentMethod, string> = {
  pix: "Pix",
  card: "Cartão",
};

export function money(cents: number, currency: string) {
  return (cents / 100).toLocaleString("pt-BR", { style: "currency", currency });
}

export function dateFilters({ from, to }: DateRange) {
  if (!from) return {};
  const start = new Date(from);
  start.setHours(0, 0, 0, 0);
  const end = new Date(to ?? from);
  end.setHours(24, 0, 0, 0);
  return { since: start.toISOString(), until: end.toISOString() };
}

export const refusals: Record<IntentStatusDetail, string> = {
  insufficient_funds: "Saldo ou limite insuficiente",
  high_risk: "Risco de fraude",
  invalid_card: "Dados do cartão inválidos",
  card_disabled: "Cartão desabilitado",
  expired_card: "Cartão vencido",
  invalid_security_code: "Código de segurança inválido",
  pending_review: "Análise pendente",
  other: "Outro motivo",
};

/** Green got paid, amber is moving, a ring waits, red went wrong. */
export const statusDots: Record<IntentStatus, string> = {
  pending: "ring-[1.5px] ring-inset ring-muted-foreground",
  processing: "bg-warning",
  in_review: "bg-warning",
  succeeded: "bg-success",
  cancelled: "bg-muted-foreground/45",
  rejected: "bg-destructive dark:bg-destructive-foreground",
  failed: "bg-destructive dark:bg-destructive-foreground",
  refunded: "bg-muted-foreground/45",
  charged_back: "bg-destructive dark:bg-destructive-foreground",
};

/** "1.234,5" and "1234.50" as cents. Nothing for what isn't an amount. */
export function readMoney(text: string) {
  const plain = text.replace(/[^\d.,]/g, "");
  const [, whole, cents = ""] =
    /^([\d.,]*?)(?:[.,](\d{1,2}))?$/.exec(plain) ?? [];
  const digits = whole?.replace(/\D/g, "") ?? "";
  if (!digits && !cents) return undefined;
  return Number(digits || 0) * 100 + Number(cents.padEnd(2, "0") || 0);
}

/** One the person can't see any more is only known by its ID. */
export const walletName = (
  wallets: readonly { id: string; name: string }[] | undefined,
  id: string,
) => wallets?.find((wallet) => wallet.id === id)?.name ?? shortId(id);
