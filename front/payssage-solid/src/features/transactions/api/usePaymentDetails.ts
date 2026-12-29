import { useQuery } from "@trieoh/front-core-solid";
import type { Intent, Refund } from "@trieoh/payssage-api/schemas";
import { untrack } from "solid-js";
import { SOON } from "@/shared/lib/query-client";
import { isOpen } from "../model/report";
import {
  paymentDisputesQuery,
  paymentQuery,
  paymentRefundsQuery,
  timelineQuery,
} from "./index";

/** What a payment comes with, all read again while something may still change. */
export function usePaymentDetails(payment: () => Intent) {
  const id = untrack(() => payment().id);
  // Someone may be paying it, or the provider sending the money back.
  const every = (refunds?: readonly Refund[]) =>
    isOpen(payment().status) ||
    refunds?.some(({ status }) => status === "pending")
      ? SOON
      : false;
  const refunds = useQuery(() => ({
    ...paymentRefundsQuery(id),
    refetchInterval: (query) => every(query.state.data),
  }));
  // Nobody reads it from here: this only keeps the page's own payment fresh.
  useQuery(() => ({
    ...paymentQuery(id),
    refetchInterval: every(refunds().data),
  }));
  const timeline = useQuery(() => ({
    ...timelineQuery(id),
    refetchInterval: every(refunds().data),
  }));
  const disputes = useQuery(() => paymentDisputesQuery(id));
  return { refunds, disputes, timeline };
}
