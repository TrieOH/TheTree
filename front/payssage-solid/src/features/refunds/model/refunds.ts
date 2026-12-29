import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";
import { DisputeStatus, RefundStatus } from "@trieoh/payssage-api/schemas";
import { choice } from "@/shared/lib/search-choice";

export const refundSearch = createSchema(
  Schema.Struct({
    /** The refunds are shown without one. */
    view: choice(["disputes"]),
    status: choice([
      ...Object.values(RefundStatus),
      ...Object.values(DisputeStatus),
    ]),
    seller: Schema.optional(Schema.String),
    group: Schema.optional(Schema.String),
  }),
);
export const refundStatuses: Record<RefundStatus, string> = {
  pending: "Em andamento",
  succeeded: "Devolvido",
  failed: "Falhou",
};
export const disputeStatuses: Record<DisputeStatus, string> = {
  opened: "Aberta",
  won: "Ganha",
  lost: "Perdida",
};
export const requesters: Record<string, string> = {
  actor: "Equipe",
  wallet_key: "Chave da carteira",
  payssage: "Payssage",
  provider: "Site do provedor",
  unknown: "Não registrado",
};
/** Refunds and disputes come without a currency, so the number goes alone. */
export const plainAmount = (cents: number) =>
  (cents / 100).toLocaleString("pt-BR", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
