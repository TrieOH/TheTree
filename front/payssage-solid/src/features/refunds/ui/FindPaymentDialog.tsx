import { useMutation } from "@trieoh/front-core-solid";
import type { Intent, Wallet } from "@trieoh/payssage-api/schemas";
import { InputLabel } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import Undo from "~icons/lucide/undo-2";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { findPayments } from "@/features/transactions/api";
import { refundable } from "@/features/transactions/model/refund";
import { Effect } from "effect";
import { act, ask, Problem } from "@/shared/lib/act";

/** Finds the payment to refund by what the buyer or the app has at hand. */
export function FindPaymentDialog(props: {
  wallet: Wallet;
  close: () => void;
  onFound: (payment: Intent) => void;
}) {
  const [text, setText] = createSignal("");
  const [error, setError] = createSignal("");
  const search = useMutation({
    mutationFn: (id: string) => findPayments([props.wallet.id], id),
  });
  const pending = () => search.result().isPending;
  async function submit() {
    setError("");
    await act(
      Effect.gen(function* () {
        const [payment] = yield* ask(
          () => search.mutateAsync(text().trim()),
          () => "Não foi possível buscar. Tente de novo.",
        );
        if (!payment)
          return yield* new Problem({
            text: "Nenhum pagamento com esse ID nesta carteira.",
          });
        if (refundable(payment) <= 0)
          return yield* new Problem({
            text: "Este pagamento não tem mais nada a devolver.",
          });
        return payment;
      }),
      { after: props.onFound, onProblem: setError },
    );
  }
  return (
    <FormDialog
      title="Nova devolução"
      description="Primeiro, encontre o pagamento."
      icon={<Undo />}
      submitLabel="Continuar"
      pendingLabel="Buscando…"
      pending={pending()}
      disabled={!text().trim()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <InputLabel
        {...accessInput}
        label="ID do pedido ou da transação"
        autocomplete="off"
        value={text()}
        disabled={pending()}
        error={error() || undefined}
        hint="O ID do pedido é o que o seu app mandou no pagamento."
        onInput={(event) => {
          setText(event.currentTarget.value);
          setError("");
        }}
      />
    </FormDialog>
  );
}
