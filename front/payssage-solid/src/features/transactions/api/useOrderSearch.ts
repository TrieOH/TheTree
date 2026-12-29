import { useNavigate } from "@tanstack/solid-router";
import { useMutation } from "@trieoh/front-core-solid";
import { toast } from "@trieoh/ui-solid";
import { Effect } from "effect";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { act, ask, Problem } from "@/shared/lib/act";
import { findPayments } from "./index";

interface Order {
  id: string;
  walletIds: readonly string[];
}

/** Opens a payment by the app's own order ID, or by the payment's. */
export function useOrderSearch() {
  const { search } = useConsoleWorkspace();
  const navigate = useNavigate();
  const payments = useMutation({
    mutationFn: ({ walletIds, id }: Order) => findPayments(walletIds, id),
  });
  const pending = () => payments.result().isPending;
  const look = (order: Order) =>
    Effect.gen(function* () {
      const found = yield* ask(
        () => payments.mutateAsync(order),
        () => "Não foi possível buscar. Tente de novo.",
      );
      if (found.length) return found;
      const where =
        order.walletIds.length > 1 ? "nas suas carteiras" : "nesta carteira";
      return yield* new Problem({
        text: `Nenhum pedido “${order.id}” ${where}.`,
      });
    });
  async function find(walletIds: readonly string[], text: string) {
    const id = text.trim();
    if (!id || pending()) return;
    await act(look({ walletIds, id }), {
      after: ([payment, ...others]) => {
        void navigate({
          to: "/admin/transactions/$intentId",
          params: { intentId: payment.id },
          search: { org: search().org, wallet: payment.wallet_id },
        });
        if (others.length)
          toast.info("Outras carteiras também têm esse pedido", {
            description: "Este é o mais recente.",
          });
      },
    });
  }
  return { pending, find };
}
