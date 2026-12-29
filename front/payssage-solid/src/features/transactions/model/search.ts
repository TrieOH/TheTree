import {
  createSchema,
  Schema,
  type Infer,
} from "@trieoh/front-core-solid/effect-schema";
import {
  IntentStatus,
  PaymentMethod,
  type Intent,
  type ListWalletIntentsParams,
} from "@trieoh/payssage-api/schemas";
import { choice } from "@/shared/lib/search-choice";
import { periodBefore, readPeriod } from "./period";
import { periodSearch } from "./period-search";
import { dateFilters } from "./transactions";

export const transactionSearch = createSchema(
  Schema.Struct({
    ...periodSearch,
    method: choice(Object.values(PaymentMethod)),
    seller: Schema.optional(Schema.String),
    group: Schema.optional(Schema.String),
    status: choice(Object.values(IntentStatus)),
    /** Every wallet of the account or organization, not just the chosen one. */
    view: choice(["all"]),
    /** In that view, the sandbox payments in place of the real ones. */
    test: Schema.optional(Schema.Boolean),
    /** What is typed in the search of the list. The router reads `q=104` as a number. */
    q: Schema.optional(Schema.Union([Schema.String, Schema.Number])),
  }),
);
export type TransactionSearch = Infer<typeof transactionSearch>;

/** What the charts and the list are both about. */
export function readScope(search: TransactionSearch, now?: Date) {
  const period = readPeriod(search, now);
  const params: ListWalletIntentsParams = {
    ...dateFilters(period),
    method: search.method,
    seller_id: search.seller || undefined,
    group_id: search.group || undefined,
  };
  return {
    period,
    params,
    /** Reaches back to the period before, to compare with it. */
    reportParams: {
      ...params,
      since: dateFilters(periodBefore(period)).since,
    } satisfies ListWalletIntentsParams,
    status: search.status,
  };
}
export type Scope = ReturnType<typeof readScope>;

/** With this left out of the URL, everything is shown. */
export const noFilters: TransactionSearch = {
  period: undefined,
  from: undefined,
  to: undefined,
  method: undefined,
  seller: undefined,
  group: undefined,
  status: undefined,
  test: undefined,
  q: undefined,
};

/** In the page of one payment, the list to go back to. */
export const paymentSearch = createSchema(
  Schema.Struct({ view: choice(["all"]) }),
);

/** Every wallet of who is chosen in the header: on the real side, if there is one. */
/** Whose payments: a wallet's, or of every wallet of an account or organization. */
export interface PaymentSource {
  id: string;
  /** Payments of the two sides are never together. */
  sandbox: boolean;
  every?: { org?: string };
}
export const everyWallet = (
  wallets: readonly { sandbox: boolean }[],
  org: string | undefined,
  test: boolean | undefined,
): PaymentSource => ({
  id: "every",
  sandbox: test ?? wallets.every((wallet) => wallet.sandbox),
  every: { org },
});

/**
 * Looks in what each row shows: the order, or the payment's ID without one. That
 * ID also counts from its start, as copied, but parts of it would match by chance.
 */
export function matchPayments(
  items: readonly Intent[],
  text: string,
  status?: IntentStatus,
) {
  const wanted = text.trim().toLowerCase();
  return items.filter(
    (item) =>
      (!status || item.status === status) &&
      ((item.external_id || item.id).toLowerCase().includes(wanted) ||
        item.id.startsWith(wanted)),
  );
}
