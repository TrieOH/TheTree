import type { Wallet } from "@trieoh/payssage-api/schemas";
import { createMemo } from "solid-js";
import { useDisputes } from "@/features/refunds/api";
import { useSellers } from "@/features/sellers/api";
import { useFailingEndpoints } from "@/features/webhooks/api";
import { attentionList } from "../model/attention";

/** Someone without access to one of these just doesn't get it in the list. */
export function useAttention(wallet: Wallet) {
  const disputes = useDisputes(wallet, () => ({ status: "opened" as const }));
  const sellers = useSellers(wallet);
  const failing = useFailingEndpoints(wallet);
  return {
    pending: () => disputes.query().isPending || sellers().isPending,
    items: createMemo(() =>
      attentionList({
        disputes: disputes.items(),
        moreDisputes: disputes.hasNext(),
        sellers: sellers().data ?? [],
        failing: failing().data ?? [],
      }),
    ),
  };
}
