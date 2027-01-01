import { createMemo, createSignal, onCleanup } from "solid-js";
import { currenciesIn, measure } from "../model/report";
import type { PaymentSource, Scope } from "../model/search";
import { appQueryClient } from "@/shared/lib/query-client";
import { reportBatch, reportQuery, useReport, type Report } from "./index";

/** The payments of a period, one currency at a time, next to the period before. */
export function useReportView(source: PaymentSource, scope: () => Scope) {
  const query = useReport(source, scope);
  const [loading, setLoading] = createSignal(false);
  const [failed, setFailed] = createSignal<Report>();
  const controller = new AbortController();
  onCleanup(() => controller.abort());

  async function loadMore() {
    const { data, isFetching, isPlaceholderData } = query();
    if (!data?.cursor || isFetching || isPlaceholderData || loading()) return;
    const { queryKey } = reportQuery(source, data.scope);
    setLoading(true);
    setFailed(undefined);
    try {
      const next = await reportBatch(
        source,
        data.scope,
        controller.signal,
        data.cursor,
      );
      // A refresh, logout or wallet change may have replaced this snapshot.
      if (
        controller.signal.aborted ||
        appQueryClient.getQueryData(queryKey) !== data
      )
        return;
      appQueryClient.setQueryData<Report>(
        queryKey,
        {
          ...next,
          items: data.items.concat(next.items),
        },
        { updatedAt: appQueryClient.getQueryState(queryKey)?.dataUpdatedAt },
      );
    } catch {
      if (!controller.signal.aborted) setFailed(() => data);
    } finally {
      if (!controller.signal.aborted) setLoading(false);
    }
  }
  const [chosen, setCurrency] = createSignal<string>();
  const shown = () => query().data?.scope ?? scope();
  const parts = createMemo(() => {
    const all = query().data?.items ?? [];
    const { since } = shown().params;
    if (!since) return { current: all, before: [] };
    const start = Date.parse(since);
    const first = all.findIndex((item) => Date.parse(item.created_at) < start);
    return first < 0
      ? { current: all, before: [] }
      : { current: all.slice(0, first), before: all.slice(first) };
  });
  const currencies = createMemo(() => currenciesIn(parts().current));
  const currency = () =>
    currencies().find((item) => item === chosen()) ?? currencies()[0] ?? "BRL";
  const inCurrency = (side: "current" | "before") =>
    parts()[side].filter((item) => item.currency === currency());
  const items = createMemo(() => inCurrency("current"));
  const before = createMemo(() => {
    const past = query().data?.cursor ? [] : inCurrency("before");
    return past.length ? measure(past) : undefined;
  });
  /** Older payments of the period didn't fit. */
  const cut = () => !!query().data?.cursor && parts().before.length === 0;
  const oldest = () => {
    const last = parts().current.at(-1);
    return last && new Date(last.created_at);
  };
  return {
    query,
    loadMore,
    loading,
    failed: () => !!failed() && failed() === query().data,
    all: () => parts().current,
    items,
    totals: createMemo(() => measure(items())),
    before,
    currencies,
    currency,
    setCurrency,
    cut,
    period: () => shown().period,
    from: () => {
      const start = shown().period.from;
      return (cut() || !start ? oldest() : start) ?? new Date();
    },
    to: () => shown().period.to ?? new Date(),
  };
}
export type ReportView = ReturnType<typeof useReportView>;
