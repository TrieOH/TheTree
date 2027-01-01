import {
  createSchema,
  Schema,
  type Infer,
} from "@trieoh/front-core-solid/effect-schema";
import type {
  AuditEntry,
  AuditEntryAction,
} from "@trieoh/payssage-api/schemas";
import { roles } from "@/features/organizations/model/organization";
import { readPeriod } from "@/features/transactions/model/period";
import { dateFilters } from "@/features/transactions/model/transactions";
import { choice } from "@/shared/lib/search-choice";
import { shortId } from "@/shared/lib/text";
import { auditSearch } from "./search";

export const auditPageSearch = createSchema(
  Schema.Struct({
    ...auditSearch,
    /** The wallet's own is shown without one. */
    view: choice(["organization", "me"]),
  }),
);

/** Whose entries are shown. The ones of a person are in no wallet. */
export type AuditSource =
  { kind: "wallet" | "organization"; id: string } | { kind: "me"; id: "me" };

export const auditActions: Record<AuditEntryAction, string> = {
  "payment.created": "Pagamento criado",
  "payment.cancelled": "Pagamento cancelado",
  "payment.refunded": "Devolução pedida",
  "wallet.created": "Carteira criada",
  "wallet.settings_changed": "Configurações alteradas",
  "wallet.sandbox_switched": "Modo sandbox alterado",
  "wallet.offered": "Transferência oferecida",
  "wallet.transferred": "Carteira transferida",
  "wallet.deleted": "Carteira excluída",
  "wallet.restored": "Carteira restaurada",
  "wallet.erased": "Carteira apagada para sempre",
  "wallet_key.created": "Chave criada",
  "wallet_key.changed": "Chave alterada",
  "wallet_key.revoked": "Chave revogada",
  "collector.created": "App do provedor criado",
  "collector.changed": "App do provedor alterado",
  "collector.enabled": "App do provedor ativado",
  "seller.connect_started": "Conexão de vendedor iniciada",
  "seller.connected": "Vendedor conectado",
  "seller.paused": "Pausa de vendedor alterada",
  "seller.disconnected": "Vendedor desconectado",
  "webhook_endpoint.created": "Endpoint criado",
  "webhook_endpoint.changed": "Endpoint alterado",
  "webhook_endpoint.secret_replaced": "Segredo do endpoint trocado",
  "webhook_endpoint.deleted": "Endpoint excluído",
  "webhook_endpoint.tested": "Endpoint testado",
  "webhook_delivery.resent": "Entrega reenviada",
  "member.invited": "Convite enviado",
  "member.uninvited": "Convite cancelado",
  "member.joined": "Pessoa entrou na equipe",
  "member.role_changed": "Permissão alterada",
  "member.removed": "Pessoa saiu da equipe",
  "organization.created": "Organização criada",
  "organization.offered": "Organização oferecida",
  "organization.transferred": "Organização transferida",
  "organization.deleted": "Organização excluída",
  "organization.restored": "Organização restaurada",
  "organization.erased": "Organização apagada para sempre",
  "account.closed": "Conta encerrada",
  "account.reopened": "Conta reaberta",
};
/** The ones that never happen in a wallet are left out of its filter. */
export const actionsOf = (
  kind: AuditSource["kind"],
): Partial<Record<AuditEntryAction, string>> =>
  kind === "wallet"
    ? Object.fromEntries(
      Object.entries(auditActions).filter(
        ([action]) => !/^(member|organization|account)\./.test(action),
      ),
    )
    : auditActions;
export const actionName = (action: AuditEntryAction) =>
  auditActions[action] ?? action;

/** Who did it. The API has the name of a key, but only the ID of a person. */
export function actorName(
  entry: Pick<AuditEntry, "actor_kind" | "actor_id" | "key_name">,
  me?: string,
) {
  const { actor_kind: kind, actor_id: id, key_name: key } = entry;
  if (kind === "payssage") return "Payssage";
  if (kind === "key") return `Chave ${key || (id ? shortId(id) : "")}`;
  if (!id) return "Alguém da equipe";
  return id === me ? "Você" : `Pessoa ${shortId(id)}`;
}

export const auditFilters = (
  search: Omit<Infer<typeof auditPageSearch>, "view">,
) => ({
  ...dateFilters(readPeriod(search)),
  action: search.action,
  target_id: search.target || undefined,
});

const fields: Record<string, string> = {
  name: "Nome",
  fee_bps: "Taxa",
  refunds_allowed: "Devoluções por apps",
  donations_allowed: "Doações",
  notify: "Quem é avisado",
  card_attempt_limit: "Tentativas de cartão",
  default_deadline_minutes: "Prazo padrão (min)",
  sandbox: "Sandbox",
  paused: "Pausado",
  can_refund: "Devolve pagamentos",
  event_types: "Eventos",
  amount_cents: "Valor",
  reason: "Motivo",
  provider: "Provedor",
  role: "Permissão",
  from: "De",
  to: "Para",
  secrets: "Segredos trocados",
  refund_id: "Devolução",
};
const notified: Record<string, string> = {
  owner: "Só o proprietário",
  admins: "Proprietário e administradores",
};
function valueText(name: string, value: unknown) {
  if (value === undefined || value === null || value === "") return "—";
  if (typeof value === "number" && name === "fee_bps")
    return `${(value / 100).toLocaleString("pt-BR")}%`;
  // Without a currency, because the entry doesn't say which.
  if (typeof value === "number" && name.endsWith("_cents"))
    return (value / 100).toLocaleString("pt-BR", { minimumFractionDigits: 2 });
  if (typeof value === "string") {
    if (name === "role")
      return (
        Object.entries(roles).find(([role]) => role === value)?.[1] ?? value
      );
    if (name === "notify") return notified[value] ?? value;
    // People and organizations are only known by their IDs.
    if (["from", "to", "refund_id"].includes(name)) return shortId(value);
  }
  if (typeof value === "boolean") return value ? "Sim" : "Não";
  if (Array.isArray(value)) return value.length ? value.join(", ") : "Todos";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}
/** Only what is different, or all there is when it was just made. */
export function changesIn({
  before,
  after,
}: Pick<AuditEntry, "before" | "after">) {
  const names = new Set([
    ...Object.keys(before ?? {}),
    ...Object.keys(after ?? {}),
  ]);
  return [...names].flatMap((name) => {
    const was = valueText(name, before?.[name]);
    const is = valueText(name, after?.[name]);
    return was === is
      ? []
      : [{ name: fields[name] ?? name, was: before ? was : undefined, is }];
  });
}
