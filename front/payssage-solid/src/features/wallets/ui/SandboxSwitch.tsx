import { useQuery } from "@trieoh/front-core-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { AlertModal, Button, Skeleton } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import FlaskConical from "~icons/lucide/flask-conical";
import { QueryState } from "@/features/admin/shell/QueryState";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import { act, ask } from "@/shared/lib/act";
import { countText } from "@/shared/lib/text";
import { sandboxPreviewQuery, useSwitchSandbox } from "../api";

function SwitchDialog(props: { wallet: Wallet; close: () => void }) {
  const preview = useQuery(() => sandboxPreviewQuery(props.wallet.id));
  const change = useSwitchSandbox(props.wallet);
  const toSandbox = !props.wallet.sandbox;
  async function confirm() {
    // Without knowing what it does, nobody should turn real charges on.
    if (!preview().data) return;
    await act(
      ask(
        () => change.mutateAsync(toSandbox),
        "Não foi possível mudar. Tente de novo.",
      ),
      {
        done: toSandbox
          ? "A carteira está em sandbox."
          : "A carteira está em produção.",
        after: props.close,
      },
    );
  }
  return (
    <AlertModal
      open
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
      variant={toSandbox ? "warning" : "destructive"}
      title={toSandbox ? "Mudar para sandbox?" : "Começar a cobrar de verdade?"}
      confirmLabel={toSandbox ? "Mudar para sandbox" : "Mudar para produção"}
      cancelLabel="Voltar"
      loading={change.result().isPending || preview().isPending}
      onConfirm={confirm}
    >
      <QueryState
        query={preview()}
        noun="o que muda"
        skeleton={<Skeleton class="h-20 w-full rounded-lg" />}
      >
        <ul class="list-disc space-y-1.5 pl-5 text-muted-foreground">
          <li>
            {toSandbox
              ? "Os apps param de cobrar de verdade. Os novos pagamentos são de teste."
              : "Os apps passam a cobrar dinheiro real dos compradores."}
          </li>
          <Show when={preview().data?.open_payments}>
            {(count) => (
              <li>
                {countText(
                  count(),
                  "pagamento em aberto termina",
                  "pagamentos em aberto terminam",
                )}{" "}
                {toSandbox ? "em produção" : "em sandbox"}, onde começaram.
              </li>
            )}
          </Show>
          <Show when={preview().data?.sellers_not_connected.length}>
            {(count) => (
              <li class="font-medium text-foreground">
                {countText(
                  count(),
                  "vendedor não está conectado",
                  "vendedores não estão conectados",
                )}{" "}
                desse lado. Os pagamentos deles serão recusados até conectarem.
              </li>
            )}
          </Show>
        </ul>
      </QueryState>
    </AlertModal>
  );
}

export function SandboxSwitch(props: { wallet: Wallet }) {
  const [open, setOpen] = createSignal(false);
  return (
    <>
      <SettingRow
        icon={<FlaskConical />}
        title={props.wallet.sandbox ? "Em sandbox" : "Em produção"}
        description={
          props.wallet.sandbox
            ? "Nenhum dinheiro se move. Passe para produção quando estiver tudo testado."
            : "Os pagamentos são reais. No sandbox você testa sem mover dinheiro."
        }
      >
        <Button variant="outline" onClick={() => setOpen(true)}>
          {props.wallet.sandbox ? "Mudar para produção" : "Mudar para sandbox"}
        </Button>
      </SettingRow>
      <Show when={open()}>
        <SwitchDialog wallet={props.wallet} close={() => setOpen(false)} />
      </Show>
    </>
  );
}
