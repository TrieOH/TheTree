import { createMemo, createSignal } from "solid-js";
import type { PaymentSource } from "@/shared/lib/query-keys";
import { currenciesIn, measure } from "../model/report";
import type { Scope } from "../model/search";
import { useReport } from "./index";

/** The payments of a period, one currency at a time, next to the period before. */
export function useReportView(source: PaymentSource, scope: () => Scope) {
  const query = useReport(source, scope);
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
    const past = query().data?.complete ? inCurrency("before") : [];
    return past.length ? measure(past) : undefined;
  });
  /** Older payments of the period didn't fit. */
  const cut = () =>
    query().data?.complete === false && parts().before.length === 0;
  const oldest = () => {
    const last = parts().current.at(-1);
    return last && new Date(last.created_at);
  };
  return {
    query,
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
