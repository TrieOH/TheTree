import type { Group, Wallet } from "@trieoh/payssage-api/schemas";
import { InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import Folders from "~icons/lucide/folders";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { filled } from "@/shared/lib/forms";
import { useGroupForm } from "../api";

/** Creates a group, or renames the one it is given. */
export function GroupDialog(props: {
  wallet: Wallet;
  group?: Group;
  /** The IDs in use: saving one of them again would rename it. */
  taken: string[];
  close: () => void;
  onSaved: (id: string) => void;
}) {
  const { wallet, group } = untrack(() => ({
    wallet: props.wallet,
    group: props.group,
  }));
  const [id, setId] = createSignal(group?.id ?? "");
  const form = useGroupForm(
    wallet,
    () => ({ id: id().trim(), label: group?.label }),
    (saved) => {
      toast.success(group ? "Grupo renomeado." : "Grupo criado.");
      props.onSaved(saved.id);
    },
  );
  const used = () => !group && props.taken.includes(id().trim());
  return (
    <FormDialog
      title={group ? "Renomear grupo" : "Novo grupo"}
      description="Um grupo junta pagamentos dentro da carteira, como os de um evento."
      icon={<Folders />}
      submitLabel={group ? "Salvar" : "Criar grupo"}
      pendingLabel="Salvando…"
      pending={form.saving()}
      error={form.failure()}
      disabled={!filled(id(), form.value("label")) || used()}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome"
        required
        maxlength={200}
        placeholder="Ex.: Festival de verão"
        disabled={form.saving()}
        {...form.field("label")}
      />
      <Show when={!group}>
        <InputLabel
          {...accessInput}
          label="ID no seu sistema"
          required
          maxlength={200}
          placeholder="Ex.: festival-verao"
          disabled={form.saving()}
          value={id()}
          error={used() ? "Já existe um grupo com esse ID." : undefined}
          hint="É o group_id que o seu app envia no pagamento. Não dá para mudar depois."
          onInput={(event) => setId(event.currentTarget.value)}
        />
      </Show>
    </FormDialog>
  );
}
