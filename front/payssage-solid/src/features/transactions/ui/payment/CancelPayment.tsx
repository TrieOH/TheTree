import type { Intent } from "@trieoh/payssage-api/schemas";
import { AlertModal, Button } from "@trieoh/ui-solid";
import { createSignal, untrack } from "solid-js";
import Ban from "~icons/lucide/ban";
import { act, ask } from "@/shared/lib/act";
import { useCancelPayment } from "../../api";

export function CancelPayment(props: { payment: Intent }) {
  const cancel = useCancelPayment(untrack(() => props.payment.id));
  const [asking, setAsking] = createSignal(false);
  async function confirm() {
    await act(
      ask(
        () => cancel.mutateAsync(),
        "Não foi possível cancelar. Tente de novo.",
        { "intent-status": "Este pagamento já terminou." },
      ),
      { done: "Pagamento cancelado." },
    );
    setAsking(false);
  }
  return (
    <>
      <Button variant="outline" onClick={() => setAsking(true)}>
        <Ban class="size-4" />
        Cancelar pagamento
      </Button>
      <AlertModal
        open={asking()}
        onOpenChange={setAsking}
        variant="destructive"
        title="Cancelar este pagamento?"
        description="O comprador não vai mais conseguir pagar com esta cobrança."
        confirmLabel="Cancelar pagamento"
        cancelLabel="Voltar"
        loading={cancel.result().isPending}
        onConfirm={confirm}
      />
    </>
  );
}
