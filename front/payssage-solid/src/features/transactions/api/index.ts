import {
  cancelIntentMutation,
  createRefundMutation,
  exportPaymentsQuery,
  getGroupQuery,
  getIntentQuery,
  getOrderQuery,
  getTimelineQuery,
  listDisputesQuery,
  listIntentsByProfileQuery,
  listRefundsQuery,
  listWalletIntentsQuery,
  reportSellersQuery,
} from "@gen/queries";
import type {
  ExportPaymentsParams,
  Intent,
  IntentPage,
  ListWalletIntentsParams,
  RefundRequest,
} from "@trieoh/payssage-api/schemas";
import { useMutation, usePagedQuery, useQuery } from "@trieoh/front-core-solid";
import { httpStatus } from "@/shared/lib/api-response";
import { featureOf, send, type Signal } from "@/shared/lib/queries";
import { appQueryClient, LIVE } from "@/shared/lib/query-client";
import { useCache } from "@/shared/lib/use-cache";
import { readNewest, splitRange } from "../model/report-pages";
import type { PaymentSource, Scope } from "../model/search";

export const pageQuery = (
  { id, every }: PaymentSource,
  params: ListWalletIntentsParams,
) =>
  every
    ? listIntentsByProfileQuery({ ...params, organization_id: every.org })
    : listWalletIntentsQuery(id, params);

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

/** The payments of a period, joined from as many pages as they take. */
export function reportQuery(source: PaymentSource, scope: Scope) {
  const params = { ...scope.reportParams, sandbox: source.sandbox };
  return {
    queryKey: [...pageQuery(source, params).queryKey, "report"],
    staleTime: LIVE,
    queryFn: async ({ signal }: Signal): Promise<Report> => ({
      ...(await readNewest(
        splitRange(params, PARTS),
        REPORT_LIMIT,
        (range, cursor) => {
          signal.throwIfAborted();
          return pageQuery(source, {
            ...params,
            ...range,
            limit: PAGE,
            cursor,
          }).queryFn();
        },
      )),
      scope,
    }),
  };
}

const LIST_SIZE = 15;
export function transactionsQuery(
  source: PaymentSource,
  scope: Scope,
  cursor?: string,
) {
  return {
    ...pageQuery(source, {
      ...scope.params,
      status: scope.status,
      sandbox: source.sandbox,
      limit: LIST_SIZE,
      cursor,
    }),
    staleTime: LIVE,
    // The charts may already have brought the first ones.
    placeholderData: (previous: IntentPage | undefined) =>
      previous ?? firstOf(reportQuery(source, scope).queryKey, scope),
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

export const useReport = (source: PaymentSource, scope: () => Scope) =>
  useQuery(() => ({
    ...reportQuery(source, scope()),
    placeholderData: (previous: Report | undefined) => previous,
  }));
export const useTransactions = (source: PaymentSource, scope: () => Scope) =>
  usePagedQuery((cursor) => transactionsQuery(source, scope(), cursor));

/** The payment as a list already brought it, without its items. */
function listed(id: string): Intent | undefined {
  const lists = [listWalletIntentsQuery, listIntentsByProfileQuery].flatMap(
    ({ queryKey }) =>
      appQueryClient.getQueriesData<{ items: Intent[] }>({ queryKey }),
  );
  for (const [, list] of lists) {
    const found = list?.items.find((item) => item.id === id);
    if (found) return found;
  }
}
export const paymentQuery = (id: string) => ({
  ...getIntentQuery(id),
  staleTime: LIVE,
  placeholderData: () => listed(id),
});
export const timelineQuery = (id: string) => ({
  ...getTimelineQuery(id),
  staleTime: LIVE,
});
export const paymentRefundsQuery = (id: string) => ({
  ...listRefundsQuery(id),
  staleTime: LIVE,
});
export const paymentDisputesQuery = (id: string) => ({
  ...listDisputesQuery(id),
  staleTime: LIVE,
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
    walletIds.map((wallet) => orNothing(getOrderQuery(wallet, id).queryFn())),
  );
  const found = orders.filter((order) => order !== undefined);
  if (found.length || !uuid.test(id))
    return found.toSorted((a, b) => b.created_at.localeCompare(a.created_at));
  const payment = await orNothing(getIntentQuery(id).queryFn());
  return payment && walletIds.includes(payment.wallet_id) ? [payment] : [];
}
export const paymentsFile = (walletId: string, params: ExportPaymentsParams) =>
  exportPaymentsQuery(walletId, params).queryFn();

/** Money moved: every list and total that counted the payment is old now. */
export function useMoneyMoved() {
  const { refresh } = useCache();
  return () =>
    void refresh(featureOf(getIntentQuery), reportSellersQuery, getGroupQuery);
}
export function useRefund(intentId: string) {
  const onSettled = useMoneyMoved();
  return useMutation({
    mutationFn: (data: RefundRequest) =>
      send(createRefundMutation, { intentId, data }),
    onSettled,
  });
}
export function useCancelPayment(intentId: string) {
  const onSettled = useMoneyMoved();
  return useMutation({
    mutationFn: () => send(cancelIntentMutation, { intentId }),
    onSettled,
  });
}
