import type { TimelineEntry } from "@trieoh/payssage-api/schemas";
import { Timeline, type TimelineItem } from "@trieoh/ui-solid";
import Alert from "~icons/lucide/triangle-alert";
import Check from "~icons/lucide/check";
import Clock from "~icons/lucide/clock";
import Plus from "~icons/lucide/plus";
import Undo from "~icons/lucide/undo-2";
import X from "~icons/lucide/x";
import { eventName } from "@/shared/lib/event-names";
import { money, refusals } from "../../model/transactions";

const names: Record<string, string> = {
  created: "Pagamento criado",
  "refund.requested": "Devolução pedida",
};
const askedBy: Record<string, string> = {
  actor: "por alguém da equipe",
  wallet_key: "por uma chave da carteira",
  payssage: "pelo Payssage",
  provider: "no site do provedor",
};

function look(what: string): Pick<TimelineItem, "icon" | "tone"> {
  if (what === "created") return { icon: <Plus /> };
  if (/succeeded|won/.test(what)) return { icon: <Check />, tone: "success" };
  if (/rejected|failed|lost|charged_back/.test(what))
    return { icon: <X />, tone: "destructive" };
  if (what === "dispute.opened") return { icon: <Alert />, tone: "warning" };
  if (what.startsWith("refund") || what.endsWith("refunded"))
    return { icon: <Undo /> };
  return what.endsWith("cancelled") ? { icon: <X /> } : { icon: <Clock /> };
}

export function PaymentTimeline(props: {
  entries: readonly TimelineEntry[];
  currency: string;
}) {
  const details = (entry: TimelineEntry) =>
    [
      entry.amount_cents === null
        ? undefined
        : money(entry.amount_cents, props.currency),
      entry.requested_by_kind && askedBy[entry.requested_by_kind],
      entry.status_detail &&
        ((refusals as Record<string, string>)[entry.status_detail] ??
          entry.status_detail),
    ]
      .filter(Boolean)
      .join(" · ");
  const items = () =>
    props.entries.map((entry, index) => ({
      id: String(index),
      title: names[entry.what] ?? eventName(entry.what),
      date: entry.at,
      description: details(entry) || undefined,
      ...look(entry.what),
    }));
  return <Timeline items={items()} ariaLabel="Linha do tempo do pagamento" />;
}
