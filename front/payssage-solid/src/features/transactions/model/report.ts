import type {
  Intent,
  IntentStatus,
  IntentStatusDetail,
  PaymentMethod,
} from "@trieoh/payssage-api/schemas";
import { keysOf } from "@/shared/lib/keys-of";
import { addDays } from "./period";
import { statuses } from "./transactions";

type Payment = Pick<
  Intent,
  | "wallet_id"
  | "currency"
  | "status"
  | "status_detail"
  | "method"
  | "amount_cents"
  | "refunded_cents"
  | "fee_cents"
  | "fee_received_cents"
  | "fee_refunded_cents"
  | "created_at"
>;

const open: readonly IntentStatus[] = ["pending", "processing", "in_review"];
export const isOpen = (status: IntentStatus) => open.includes(status);
/** A refunded payment was approved first, so it still counts. */
export const isApproved = (status: IntentStatus) =>
  status === "succeeded" || status === "refunded";

export function countBy<K extends string>(keys: readonly K[]) {
  const counts = new Map<K, number>();
  for (const key of keys) counts.set(key, (counts.get(key) ?? 0) + 1);
  return counts;
}

/** The most used currency first. Amounts of two of them never add up. */
export const currenciesIn = (items: readonly Payment[]) =>
  [...countBy(items.map((item) => item.currency))]
    .toSorted((a, b) => b[1] - a[1])
    .map(([currency]) => currency);

export function measure(items: readonly Payment[]) {
  const sum = {
    count: items.length,
    /** The ones that got to an end, good or bad. */
    closed: 0,
    approvedCount: 0,
    approved: 0,
    refunded: 0,
    open: 0,
    /** The wallet's cut, without what went back with refunds. */
    fee: 0,
  };
  for (const item of items) {
    sum.refunded += item.refunded_cents;
    if (isOpen(item.status)) {
      sum.open += item.amount_cents;
      continue;
    }
    sum.closed += 1;
    if (!isApproved(item.status)) continue;
    sum.approvedCount += 1;
    sum.approved += item.amount_cents;
    sum.fee +=
      (item.fee_received_cents ?? item.fee_cents) - item.fee_refunded_cents;
  }
  return {
    ...sum,
    ticket: sum.approvedCount ? sum.approved / sum.approvedCount : 0,
    approvalRate: sum.closed ? sum.approvedCount / sum.closed : 0,
  };
}
export type Measures = ReturnType<typeof measure>;

export type BucketUnit = "day" | "week" | "month";
export interface Bucket extends Measures {
  start: Date;
}

function bucketStart(date: Date, unit: BucketUnit) {
  const day = addDays(date, 0);
  if (unit === "week") return addDays(day, -((day.getDay() + 6) % 7));
  if (unit === "month") day.setDate(1);
  return day;
}
function nextBucket(start: Date, unit: BucketUnit) {
  if (unit === "month")
    return new Date(start.getFullYear(), start.getMonth() + 1, 1);
  return addDays(start, unit === "week" ? 7 : 1);
}
/** Few enough bars to tell apart, whatever the period. */
export function unitFor(from: Date, to: Date): BucketUnit {
  const days = (to.getTime() - from.getTime()) / 864e5;
  return days <= 45 ? "day" : days <= 400 ? "week" : "month";
}

/** One entry per day, week or month, the ones with nothing included. */
export function overTime(
  items: readonly Payment[],
  from: Date,
  to: Date,
  unit = unitFor(from, to),
): Bucket[] {
  const groups = new Map<number, Payment[]>();
  for (
    let start = bucketStart(from, unit);
    start <= to;
    start = nextBucket(start, unit)
  )
    groups.set(start.getTime(), []);
  for (const item of items)
    groups
      .get(bucketStart(new Date(item.created_at), unit).getTime())
      ?.push(item);
  return [...groups].map(([start, group]) => ({
    start: new Date(start),
    ...measure(group),
  }));
}

export function byStatus(items: readonly Payment[]) {
  const counts = countBy(items.map((item) => item.status));
  return keysOf(statuses)
    .map((status) => ({ status, count: counts.get(status) ?? 0 }))
    .filter((row) => row.count > 0)
    .toSorted((a, b) => b.count - a.count);
}

export function byMethod(items: readonly Payment[]) {
  return (["pix", "card"] satisfies PaymentMethod[]).map((method) => ({
    method,
    ...measure(items.filter((item) => item.method === method)),
  }));
}

/** The wallets that were paid something, the one that got the most first. */
export function byWallet(items: readonly Payment[]) {
  const wallets = new Map<string, Payment[]>();
  for (const item of items) {
    const own = wallets.get(item.wallet_id);
    if (own) own.push(item);
    else wallets.set(item.wallet_id, [item]);
  }
  return [...wallets]
    .map(([id, own]) => ({ id, ...measure(own) }))
    .toSorted((a, b) => b.approved - a.approved);
}

export function byRefusal(items: readonly Payment[]) {
  const reasons = items
    .filter((item) => item.status === "rejected" || item.status === "failed")
    .map((item): IntentStatusDetail => item.status_detail ?? "other");
  return [...countBy(reasons)]
    .map(([reason, count]) => ({ reason, count }))
    .toSorted((a, b) => b.count - a.count);
}

export const HOURS_PER_CELL = 2;
/** Payments made per weekday, Monday first, and slice of the day. */
export function byMoment(items: readonly Payment[]) {
  const week = Array.from({ length: 7 }, () =>
    Array.from({ length: 24 / HOURS_PER_CELL }, () => 0),
  );
  for (const item of items) {
    const at = new Date(item.created_at);
    week[(at.getDay() + 6) % 7][Math.floor(at.getHours() / HOURS_PER_CELL)]++;
  }
  return week;
}
