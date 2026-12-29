import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Button, Callout, Dialog, InputLabel, Switch } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, Show } from "solid-js";
import Key from "~icons/lucide/key-round";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { SecretField } from "@/shared/ui/SecretField";
import { act, ask } from "@/shared/lib/act";
import { useCreateKey } from "../api";

export function CreateKeyDialog(props: { wallet: Wallet; close: () => void }) {
  const create = useCreateKey(props.wallet);
  const [name, setName] = createSignal("");
  const [refunds, setRefunds] = createSignal(false);
  const [error, setError] = createSignal("");
  const [created, setCreated] = createSignal("");
  const refundId = createUniqueId();
  async function submit() {
    setError("");
    await act(
      ask(
        () =>
          create.mutateAsync({ name: name().trim(), can_refund: refunds() }),
        "Não foi possível criar a chave. Tente de novo.",
      ),
      { after: ({ key }) => setCreated(key), onProblem: setError },
    );
  }
  return (
    <Show
      when={!created()}
      fallback={
        <Dialog
          open
          class="sm:max-w-130"
          title="Guarde a chave agora"
          description="Ela só aparece esta vez. Se perder, crie outra e revogue esta."
          // Closing by accident would lose it.
          preventClose
          closable={false}
          onOpenChange={() => undefined}
          footer={<Button onClick={() => props.close()}>Já guardei</Button>}
        >
          <div class="grid gap-4 text-sm">
            <SecretField value={created()} label="Chave da carteira" shown />
            <p class="text-muted-foreground">
              O seu app envia a chave no cabeçalho{" "}
              <code class="font-mono text-foreground">X-API-Key</code>. Ela
              cobra em nome da carteira, então deixe só no servidor.
            </p>
          </div>
        </Dialog>
      }
    >
      <FormDialog
        title="Nova chave"
        description={`Para um app usar a carteira ${props.wallet.name}`}
        icon={<Key />}
        submitLabel="Criar chave"
        pendingLabel="Criando…"
        pending={create.result().isPending}
        disabled={!name().trim()}
        close={props.close}
        onSubmit={() => void submit()}
      >
        <InputLabel
          {...accessInput}
          label="Nome"
          required
          maxlength={100}
          placeholder="Ex.: Servidor de produção"
          value={name()}
          disabled={create.result().isPending}
          error={error() || undefined}
          onInput={(event) => {
            setName(event.currentTarget.value);
            setError("");
          }}
        />
        <div class="flex items-center justify-between gap-4">
          <label for={refundId}>
            <span class="font-medium">Pode devolver pagamentos</span>
            <span class="mt-0.5 block text-[13px] text-muted-foreground">
              Deixe desligado se o app não faz devoluções.
            </span>
          </label>
          <Switch
            id={refundId}
            checked={refunds()}
            onChange={setRefunds}
            disabled={create.result().isPending}
          />
        </div>
        <Show when={refunds() && !props.wallet.refunds_allowed}>
          <Callout shape="soft" tone="warning">
            As devoluções por apps estão desligadas nas configurações da
            carteira. A chave só vai devolver depois de ligar.
          </Callout>
        </Show>
      </FormDialog>
    </Show>
  );
}
