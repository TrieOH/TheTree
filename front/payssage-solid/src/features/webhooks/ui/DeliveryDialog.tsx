import type {
  Wallet,
  WebhookDelivery,
  WebhookDeliveryStatus,
} from "@trieoh/payssage-api/schemas";
import { Button, CodeBlock, Dialog, Skeleton, toast } from "@trieoh/ui-solid";
import { Show, untrack } from "solid-js";
import RotateCw from "~icons/lucide/rotate-cw";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { QueryState } from "@/features/admin/shell/QueryState";
import { dateTimeText } from "@/shared/lib/dates";
import { eventName } from "@/shared/lib/event-names";
import { StatusText } from "@/shared/ui/StatusText";
import { act, ask } from "@/shared/lib/act";
import { useDelivery, useEvent, useResend } from "../api";
import { deliveryStatuses } from "../model/webhooks";
import { EventPayload, EventPaymentLink } from "./EventDetails";

const tones = { pending: "moving", delivered: "good", failed: "bad" } as const;
export const DeliveryStatus = (props: { status: WebhookDeliveryStatus }) => (
  <StatusText tone={tones[props.status]}>
    {deliveryStatuses[props.status]}
  </StatusText>
);

/** One delivery: what was sent, and what the endpoint answered. */
export function DeliveryDialog(props: {
  wallet: Wallet;
  delivery: WebhookDelivery;
  close: () => void;
}) {
  const { may } = useConsoleWorkspace();
  const listed = untrack(() => props.delivery);
  const query = useDelivery(props.wallet, listed);
  const delivery = () => query().data ?? listed;
  const event = useEvent(props.wallet, listed.event_id);
  const resend = useResend(props.wallet);
  const send = () =>
    act(
      ask(
        () => resend.mutateAsync(listed.id),
        "Não foi possível reenviar. Tente de novo.",
      ),
      {
        after: ({ status }) => {
          if (status === "failed") toast.error("O endpoint falhou de novo.");
          else
            toast.success(
              status === "delivered" ? "Evento entregue." : "Evento na fila.",
            );
          props.close();
        },
      },
    );
  return (
    <Dialog
      open
      class="sm:max-w-150"
      title={
        event().data ? eventName(event().data?.event_type ?? "") : "Entrega"
      }
      description={`Entrega de ${dateTimeText(listed.created_at)}`}
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
      footer={
        <>
          <EventPaymentLink event={event().data} />
          <Show when={may("admin")}>
            <Button
              disabled={resend.result().isPending}
              onClick={() => void send()}
            >
              <RotateCw class="size-4" />
              {resend.result().isPending ? "Reenviando…" : "Reenviar"}
            </Button>
          </Show>
        </>
      }
    >
      <div class="grid gap-4 text-sm">
        <dl class="grid grid-cols-2 gap-4 sm:grid-cols-3">
          <div>
            <dt class="text-xs text-muted-foreground">Status</dt>
            <dd class="mt-1">
              <DeliveryStatus status={delivery().status} />
            </dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Tentativas</dt>
            <dd class="mt-1 tabular-nums">{delivery().attempts} de 5</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Última tentativa</dt>
            <dd class="mt-1 tabular-nums">
              <Show when={delivery().last_attempted_at} keyed fallback="—">
                {(at) => dateTimeText(at)}
              </Show>
            </dd>
          </div>
        </dl>
        <QueryState
          query={event()}
          noun="o evento"
          skeleton={<Skeleton class="h-32 w-full rounded-lg" />}
        >
          <Show when={event().data} keyed>
            {(sent) => <EventPayload event={sent} />}
          </Show>
        </QueryState>
        <Show
          when={delivery().response_body}
          keyed
          fallback={
            <p class="text-muted-foreground">
              {delivery().response_status
                ? `O endpoint respondeu ${delivery().response_status}, sem texto.`
                : "O endpoint ainda não respondeu."}
            </p>
          }
        >
          {(body) => (
            <CodeBlock
              filename={`Resposta ${delivery().response_status ?? ""}`}
              code={body}
              format={false}
              showLineNumbers={false}
            />
          )}
        </Show>
      </div>
    </Dialog>
  );
}
