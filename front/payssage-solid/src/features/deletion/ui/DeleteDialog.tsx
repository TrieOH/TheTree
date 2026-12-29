import { InputLabel, Skeleton, Callout } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import Trash from "~icons/lucide/trash-2";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { QueryState } from "@/features/admin/shell/QueryState";
import { dateText } from "@/shared/lib/dates";
import { act, ask } from "@/shared/lib/act";
import { useDelete, useDeletionPreview } from "../api";
import {
  deletionBlock,
  deletionContents,
  type Deletable,
} from "../model/deletion";

const texts = {
  wallet: {
    title: "Excluir carteira",
    label: "Nome da carteira",
    off: "As chaves param de funcionar na hora e a carteira não recebe mais pagamentos.",
    done: "Carteira excluída.",
  },
  organization: {
    title: "Excluir organização",
    label: "Nome da organização",
    off: "A equipe perde o acesso na hora e nenhuma carteira dela recebe mais pagamentos.",
    done: "Organização excluída.",
  },
};

/** Says what goes away and until when it can come back, before asking for the name. */
export function DeleteDialog(props: {
  kind: Deletable;
  item: { id: string; name: string };
  close: () => void;
  onDeleted: () => void;
}) {
  const { kind, item } = untrack(() => ({
    kind: props.kind,
    item: props.item,
  }));
  const text = texts[kind];
  const preview = useDeletionPreview(kind, item.id);
  const remove = useDelete(kind);
  const pending = () => remove.result().isPending;
  const [name, setName] = createSignal("");
  const [error, setError] = createSignal("");
  const block = () => {
    const found = preview().data;
    return found && deletionBlock(found);
  };
  const contents = () => {
    const found = preview().data;
    return found && deletionContents(found, kind);
  };
  const ready = () =>
    preview().isSuccess && !block() && name().trim() === item.name;
  async function submit() {
    const until = preview().data?.erased_at;
    if (!ready() || !until) return;
    setError("");
    await act(
      ask(
        () => remove.mutateAsync(item.id),
        "Não foi possível excluir. Tente de novo.",
        {
          "payments-in-progress":
            "Um pagamento ou uma devolução começou agora. Espere terminar e tente de novo.",
        },
      ),
      {
        done: `${text.done} Dá para restaurar até ${dateText(until)}.`,
        after: props.onDeleted,
        onProblem: (problem) => {
          setError(problem);
          void preview().refetch();
        },
      },
    );
  }
  return (
    <FormDialog
      danger
      title={text.title}
      description={item.name}
      icon={<Trash />}
      submitLabel="Excluir"
      pendingLabel="Excluindo…"
      pending={pending()}
      disabled={!ready()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <QueryState
        query={preview()}
        noun="o que seria apagado"
        skeleton={<Skeleton class="h-28 w-full rounded-lg" />}
      >
        <Show
          when={!block()}
          fallback={
            <Callout tone="warning" title="Ainda não dá para excluir">
              Há {block()}. Espere terminarem ou cancele antes.
            </Callout>
          }
        >
          <ul class="list-disc space-y-1.5 pl-5 text-muted-foreground">
            <li>{text.off}</li>
            <li>
              Você pode restaurar tudo até{" "}
              <strong class="font-medium text-foreground">
                {dateText(preview().data?.erased_at ?? "")}
              </strong>
              .
            </li>
            <li>
              Depois disso{" "}
              {contents() ? `${contents()} são apagados` : "ela é apagada"} para
              sempre. Só a auditoria fica.
            </li>
          </ul>
          <InputLabel
            {...accessInput}
            label={text.label}
            autocomplete="off"
            hint={`Digite “${item.name}” para confirmar.`}
            value={name()}
            disabled={pending()}
            error={error() || undefined}
            onInput={(event) => setName(event.currentTarget.value)}
          />
        </Show>
      </QueryState>
    </FormDialog>
  );
}
