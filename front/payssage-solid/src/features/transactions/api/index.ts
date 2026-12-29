import {
  cancelIntent,
  createRefund,
  exportPayments,
  getIntent,
  getOrder,
  getTimeline,
  listDisputes,
  listIntentsByProfile,
  listRefunds,
  listWalletIntents,
} from "@trieoh/payssage-api";
import type {
  ExportPaymentsParams,
  Intent,
  IntentPage,
  ListWalletIntentsParams,
  RefundRequest,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import {
  dataOf,
  httpStatus,
  itemsOf,
  type Signal,
} from "@/shared/lib/api-response";
import { usePagedQuery } from "@/shared/lib/paged-query";
import { appQueryClient, LIVE } from "@/shared/lib/query-client";
import {
  disputeKeys,
  groupKeys,
  type PaymentSource,
  refundKeys,
  sellerKeys,
  transactionKeys,
} from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";
import { readNewest, splitRange } from "../model/report-pages";
import type { Scope } from "../model/search";

const readPage = (
  { id, every }: PaymentSource,
  params: ListWalletIntentsParams,
  signal: Signal,
): Promise<IntentPage> =>
  every
    ? dataOf(
        listIntentsByProfile({ ...params, organization_id: every.org }, signal),
      )
    : dataOf(listWalletIntents(id, params, signal));

const PAGE = 200;
/** How many parts of the period are asked for at the same time. */
const PARTS = 4;
/** The charts are made here from the payments, so there has to be an end. */
export const REPORT_LIMIT = 1_000;
export interface Report {
  /** The newest first. */
  items: Intent[];
  /** False when there were older ones that didn't fit. */
  complete: boolean;
  /** What was asked for, since an old answer stays on screen for a moment. */
  scope: Scope;
}

export function reportQuery(
  actorId: string | undefined,
  source: PaymentSource,
  scope: Scope,
) {
  const params = { ...scope.reportParams, sandbox: source.sandbox };
  return {
    queryKey: transactionKeys.report(actorId, source, params),
    staleTime: LIVE,
    queryFn: async ({ signal }: Signal): Promise<Report> => ({
      ...(await readNewest(
        splitRange(params, PARTS),
        REPORT_LIMIT,
        (range, cursor) =>
          readPage(
            source,
            { ...params, ...range, limit: PAGE, cursor },
            { signal },
          ),
      )),
      scope,
    }),
  };
}

const LIST_SIZE = 15;
export function transactionsQuery(
  actorId: string | undefined,
  source: PaymentSource,
  scope: Scope,
  cursor?: string,
) {
  const params: ListWalletIntentsParams = {
    ...scope.params,
    status: scope.status,
    sandbox: source.sandbox,
    limit: LIST_SIZE,
    cursor,
  };
  return {
    queryKey: transactionKeys.list(actorId, source, params),
    staleTime: LIVE,
    // The charts may already have brought the first ones.
    placeholderData: (previous: IntentPage | undefined) =>
      previous ?? firstOf(reportQuery(actorId, source, scope).queryKey, scope),
    queryFn: ({ signal }: Signal) => readPage(source, params, { signal }),
  };
}
function firstOf(
  reportKey: readonly unknown[],
  { params, status }: Scope,
): IntentPage | undefined {
  const report = appQueryClient.getQueryData<Report>(reportKey);
  if (!report) return;
  const since = params.since ? Date.parse(params.since) : 0;
  const items = report.items
    .filter(
      (item) =>
        Date.parse(item.created_at) >= since &&
        (!status || item.status === status),
    )
    .slice(0, LIST_SIZE);
  return { items, next_cursor: null };
}

export function useReport(source: PaymentSource, scope: () => Scope) {
  const { auth } = useAuth();
  return useQuery(() => ({
    ...reportQuery(auth.profile()?.id, source, scope()),
    placeholderData: (previous: Report | undefined) => previous,
  }));
}
export function useTransactions(source: PaymentSource, scope: () => Scope) {
  const { auth } = useAuth();
  return usePagedQuery((cursor) =>
    transactionsQuery(auth.profile()?.id, source, scope(), cursor),
  );
}

/** The payment as a list already brought it, without its items. */
function listed(id: string): Intent | undefined {
  const lists = appQueryClient.getQueriesData<{ items?: Intent[] }>({
    queryKey: transactionKeys.all,
  });
  for (const [, list] of lists) {
    if (!Array.isArray(list?.items)) continue;
    const found = list.items.find((item) => item.id === id);
    if (found) return found;
  }
}
export const paymentQuery = (actorId: string | undefined, id: string) => ({
  queryKey: transactionKeys.one(actorId, id, "payment"),
  staleTime: LIVE,
  placeholderData: () => listed(id),
  queryFn: ({ signal }: Signal) => dataOf(getIntent(id, { signal })),
});
export const timelineQuery = (actorId: string | undefined, id: string) => ({
  queryKey: transactionKeys.one(actorId, id, "timeline"),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) => itemsOf(getTimeline(id, { signal })),
});
export const paymentRefundsQuery = (
  actorId: string | undefined,
  id: string,
) => ({
  queryKey: transactionKeys.one(actorId, id, "refunds"),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) => itemsOf(listRefunds(id, { signal })),
});
export const paymentDisputesQuery = (
  actorId: string | undefined,
  id: string,
) => ({
  queryKey: transactionKeys.one(actorId, id, "disputes"),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) => itemsOf(listDisputes(id, { signal })),
});

const uuid = /^[\da-f]{8}(-[\da-f]{4}){3}-[\da-f]{12}$/i;
const orNothing = (answer: Promise<Intent>) =>
  answer.catch((error) => {
    if (httpStatus(error) === 404) return undefined;
    throw error;
  });
/**
 * What the wallets have by the app's own order ID, or by the payment's. Two of
 * them may have the same order, and then the newest comes first.
 */
export async function findPayments(walletIds: readonly string[], id: string) {
  const orders = await Promise.all(
    walletIds.map((wallet) =>
      orNothing(dataOf(getOrder(wallet, encodeURIComponent(id)))),
    ),
  );
  const found = orders.filter((order) => order !== undefined);
  if (found.length || !uuid.test(id))
    return found.toSorted((a, b) => b.created_at.localeCompare(a.created_at));
  const payment = await orNothing(dataOf(getIntent(id)));
  return payment && walletIds.includes(payment.wallet_id) ? [payment] : [];
}
export const paymentsFile = (walletId: string, params: ExportPaymentsParams) =>
  dataOf(exportPayments(walletId, params));

/** Money moved: every list and total that counted the payment is old now. */
export function useMoneyMoved() {
  const { refresh } = useCache();
  return () =>
    void refresh(
      transactionKeys.all,
      refundKeys.all,
      disputeKeys.all,
      sellerKeys.reports,
      groupKeys.totals,
    );
}
export function useRefund(intentId: string) {
  const onSettled = useMoneyMoved();
  return useMutation({
    mutationFn: (input: RefundRequest) => dataOf(createRefund(intentId, input)),
    onSettled,
  });
}
export function useCancelPayment(intentId: string) {
  const onSettled = useMoneyMoved();
  return useMutation({
    mutationFn: () => dataOf(cancelIntent(intentId)),
    onSettled,
  });
}
