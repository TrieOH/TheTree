import type { WebhookEvent } from "@trieoh/payssage-api/schemas";
import { Link } from "@tanstack/solid-router";
import { buttonVariants, CodeBlock } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";

/** The event as it was sent. A payment's data is emptied after 90 days. */
export const EventPayload = (props: { event: WebhookEvent }) => (
  <Show
    when={Object.keys(props.event.payload ?? {}).length}
    fallback={
      <p class="rounded-lg border border-dashed border-border px-4 py-5 text-center text-sm text-muted-foreground">
        O conteúdo deste evento já foi apagado. Ele fica guardado por 90 dias.
      </p>
    }
  >
    <CodeBlock
      class="[&_pre]:max-h-80"
      filename={`${props.event.event_type}.json`}
      format={false}
      showLineNumbers={false}
      code={JSON.stringify(props.event.payload, null, 2)}
    />
  </Show>
);

/** Goes to the payment an event is about, if it is about one. */
export function EventPaymentLink(props: { event?: WebhookEvent }) {
  const { search } = useConsoleWorkspace();
  return (
    <Show when={props.event?.intent_id}>
      {(id) => (
        <Link
          to="/admin/transactions/$intentId"
          params={{ intentId: id() }}
          search={{ org: search().org, wallet: props.event?.wallet_id }}
          class={buttonVariants({ variant: "outline" })}
        >
          Abrir transação
          <ArrowRight class="size-4" />
        </Link>
      )}
    </Show>
  );
}
