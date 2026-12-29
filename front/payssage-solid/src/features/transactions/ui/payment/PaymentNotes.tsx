import type { Intent } from "@trieoh/payssage-api/schemas";
import { Callout } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { refusals } from "../../model/transactions";

/** What the person should know, or do, about this payment. */
export function PaymentNotes(props: { payment: Intent }) {
  return (
    <>
      <Show when={props.payment.unfollowed}>
        <Callout tone="warning" title="Sem acompanhamento">
          O vendedor se desconectou com este pagamento em aberto. Confira no
          site do provedor como ele terminou.
        </Callout>
      </Show>
      <Show when={props.payment.late}>
        <Callout tone="warning" title="Pago depois do prazo">
          O Payssage não devolve sozinho. Decida se você entrega o pedido ou
          devolve o dinheiro.
        </Callout>
      </Show>
      <Show when={props.payment.status_detail}>
        {(detail) => (
          <Callout title="O provedor informou">{refusals[detail()]}</Callout>
        )}
      </Show>
    </>
  );
}
