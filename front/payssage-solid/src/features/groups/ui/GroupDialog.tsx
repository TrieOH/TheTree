import type { Group, Wallet } from "@trieoh/payssage-api/schemas";
import { InputLabel } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Folders from "~icons/lucide/folders";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { act, ask } from "@/shared/lib/act";
import { useSaveGroup } from "../api";
import { groupInput } from "../model/group";

/** Creates a group, or renames the one it is given. */
export function GroupDialog(props: {
  wallet: Wallet;
  group?: Group;
  /** The IDs in use: saving one of them again would rename it. */
  taken: string[];
  close: () => void;
  onSaved: (id: string) => void;
}) {
  const save = useSaveGroup(props.wallet);
  const pending = () => save.result().isPending;
  const [label, setLabel] = createSignal(props.group?.label ?? "");
  const [id, setId] = createSignal(props.group?.id ?? "");
  const [error, setError] = createSignal("");
  const used = () => !props.group && props.taken.includes(id().trim());
  const input = () => groupInput.safeParse({ id: id(), label: label() });
  async function submit() {
    const parsed = input();
    if (!parsed.success || used()) return;
    await act(
      ask(
        () => save.mutateAsync(parsed.data),
        "Não foi possível salvar. Tente de novo.",
      ),
      {
        done: props.group ? "Grupo renomeado." : "Grupo criado.",
        after: () => props.onSaved(parsed.data.id),
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title={props.group ? "Renomear grupo" : "Novo grupo"}
      description="Um grupo junta pagamentos dentro da carteira, como os de um evento."
      icon={<Folders />}
      submitLabel={props.group ? "Salvar" : "Criar grupo"}
      pendingLabel="Salvando…"
      pending={pending()}
      disabled={!input().success || used()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome"
        required
        maxlength={200}
        placeholder="Ex.: Festival de verão"
        disabled={pending()}
        value={label()}
        error={error() || undefined}
        onInput={(event) => {
          setLabel(event.currentTarget.value);
          setError("");
        }}
      />
      <Show when={!props.group}>
        <InputLabel
          {...accessInput}
          label="ID no seu sistema"
          required
          maxlength={200}
          placeholder="Ex.: festival-verao"
          disabled={pending()}
          value={id()}
          error={used() ? "Já existe um grupo com esse ID." : undefined}
          hint="É o group_id que o seu app envia no pagamento. Não dá para mudar depois."
          onInput={(event) => setId(event.currentTarget.value)}
        />
      </Show>
    </FormDialog>
  );
}
