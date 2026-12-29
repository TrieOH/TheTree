import {
  createSchema,
  maxLength,
  minLength,
  refine,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";
import { WebhookDeliveryStatus } from "@trieoh/payssage-api/schemas";
import { eventName } from "@/shared/lib/event-names";
import { choice } from "@/shared/lib/search-choice";

export const webhookSearch = createSchema(
  Schema.Struct({
    /** The endpoints are shown without one. */
    view: choice(["events"]),
    endpoint: Schema.optional(Schema.String),
    status: choice(Object.values(WebhookDeliveryStatus)),
    event: Schema.optional(Schema.String),
  }),
);
export const deliveryStatuses: Record<WebhookDeliveryStatus, string> = {
  pending: "Na fila",
  delivered: "Entregue",
  failed: "Falhou",
};
/** What an endpoint can ask for. Each one is a whole group of events. */
export const eventGroups = [
  { value: "payment.*", label: "Pagamentos" },
  { value: "refund.*", label: "Devoluções" },
  { value: "dispute.*", label: "Disputas" },
  { value: "seller.*", label: "Vendedores" },
] as const;

const isWebAddress = (text: string) =>
  ["https:", "http:"].includes(URL.parse(text)?.protocol ?? "");
export const endpointInput = createSchema(
  Schema.Struct({
    name: Schema.Trim.pipe(minLength(1)),
    url: Schema.Trim.pipe(maxLength(2048), refine(isWebAddress)),
  }),
);

/** Reads the events of an endpoint for people. None chosen means all. */
export function eventsText(types: readonly string[]) {
  if (!types.length) return "Todos os eventos";
  return types
    .map(
      (type) =>
        eventGroups.find((group) => group.value === type)?.label ??
        eventName(type),
    )
    .join(", ");
}
