import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import type { Intent } from "@trieoh/payssage-api/schemas";
import { ChartPanel } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { dateTimeText } from "@/shared/lib/dates";
import { providerName } from "@/shared/lib/providers";
import { Fact } from "@/shared/ui/Fact";
import { shortId } from "@/shared/lib/text";
import { methods } from "../../model/transactions";

export function PaymentFacts(props: { payment: Intent }): JSX.Element {
  const { search } = useConsoleWorkspace();
  const all = (filter: { seller?: string; group?: string }) => ({
    ...search(),
    wallet: props.payment.wallet_id,
    period: "all",
    ...filter,
  });
  return (
    <ChartPanel title="Detalhes">
      <dl class="-my-1.5">
        <Show when={props.payment.external_id}>
          {(order) => (
            <Fact label="Pedido" copy={order()}>
              <span class="font-mono text-[13px]" title={order()}>
                {order()}
              </span>
            </Fact>
          )}
        </Show>
        <Fact label="Método">
          {props.payment.method
            ? methods[props.payment.method]
            : "Não informado"}
        </Fact>
        <Fact label="Provedor">{providerName(props.payment.provider)}</Fact>
        <Fact label="Vendedor" copy={props.payment.seller_id}>
          <Link
            class="font-mono text-[13px] text-ink hover:underline"
            title="Ver as transações deste vendedor"
            to="/admin/transactions"
            search={all({ seller: props.payment.seller_id })}
          >
            {shortId(props.payment.seller_id)}
          </Link>
        </Fact>
        <Show when={props.payment.group_id}>
          {(group) => (
            <Fact label="Grupo">
              <Link
                class="text-ink hover:underline"
                title="Ver as transações deste grupo"
                to="/admin/transactions"
                search={all({ group: group() })}
              >
                {group()}
              </Link>
            </Fact>
          )}
        </Show>
        <Fact label="Criado em">{dateTimeText(props.payment.created_at)}</Fact>
        <Show when={props.payment.paid_at}>
          {(at) => <Fact label="Pago em">{dateTimeText(at())}</Fact>}
        </Show>
        <Show when={!props.payment.paid_at && props.payment.expires_at}>
          {(at) => <Fact label="Prazo">{dateTimeText(at())}</Fact>}
        </Show>
      </dl>
    </ChartPanel>
  );
}
