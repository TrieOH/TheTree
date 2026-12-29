import type { Collector } from "@trieoh/payssage-api/schemas";
import { AlertModal, Skeleton } from "@trieoh/ui-solid";
import { Show, untrack } from "solid-js";
import { QueryState } from "@/features/admin/shell/QueryState";
import { act, ask } from "@/shared/lib/act";
import { countText } from "@/shared/lib/text";
import { useCollectorPreview, useEnableCollector } from "../api";
import { collectorProblems } from "../model/collector";

/** Says who would have to connect again before new payments change of app. */
export function EnableDialog(props: {
  collector: Collector;
  close: () => void;
}) {
  const id = untrack(() => props.collector.id);
  const preview = useCollectorPreview(id);
  const enable = useEnableCollector(id);
  async function confirm() {
    if (!preview().data) return;
    await act(
      ask(
        () => enable.mutateAsync(),
        "Não foi possível ativar. Tente de novo.",
        collectorProblems,
      ),
      { done: "App ativado.", after: props.close },
    );
  }
  return (
    <AlertModal
      open
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
      variant="warning"
      title={`Ativar ${props.collector.name}?`}
      confirmLabel="Ativar"
      cancelLabel="Voltar"
      loading={enable.result().isPending || preview().isPending}
      onConfirm={confirm}
    >
      <QueryState
        query={preview()}
        noun="o que muda"
        skeleton={<Skeleton class="h-20 w-full rounded-lg" />}
      >
        <ul class="list-disc space-y-1.5 pl-5 text-muted-foreground">
          <li>
            Os novos pagamentos passam por este app, e a sua taxa vai para o
            dono dele.
          </li>
          <Show when={preview().data?.open_payments}>
            {(count) => (
              <li>
                {countText(
                  count(),
                  "pagamento em aberto termina",
                  "pagamentos em aberto terminam",
                )}{" "}
                no app em que começaram.
              </li>
            )}
          </Show>
          <Show when={preview().data?.sellers_to_reconnect.length}>
            {(count) => (
              <li class="font-medium text-foreground">
                {countText(
                  count(),
                  "vendedor precisa conectar",
                  "vendedores precisam conectar",
                )}{" "}
                de novo neste app. Até lá, os pagamentos{" "}
                {count() === 1 ? "dele" : "deles"} são recusados.
              </li>
            )}
          </Show>
        </ul>
      </QueryState>
    </AlertModal>
  );
}
