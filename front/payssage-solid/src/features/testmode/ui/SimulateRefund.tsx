import { Button } from "@trieoh/ui-solid";
import { untrack } from "solid-js";
import TestTube from "~icons/lucide/test-tube-diagonal";
import { act, ask } from "@/shared/lib/act";
import { useSimulateRefund } from "../api";
import { simulationProblems } from "../model/simulation";

/** Marks a payment as refunded, without a provider or any money. */
export function SimulateRefund(props: { intentId: string }) {
  const refund = useSimulateRefund(untrack(() => props.intentId));
  const run = () =>
    act(
      ask(
        () => refund.mutateAsync(),
        "Não foi possível simular. Tente de novo.",
        simulationProblems,
      ),
      { done: "Devolução simulada." },
    );
  return (
    <Button
      variant="outline"
      disabled={refund.result().isPending}
      onClick={() => void run()}
    >
      <TestTube class="size-4" />
      {refund.result().isPending ? "Simulando…" : "Simular devolução"}
    </Button>
  );
}
