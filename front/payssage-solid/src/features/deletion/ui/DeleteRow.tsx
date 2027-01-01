import { Button } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Trash from "~icons/lucide/trash-2";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import type { Deletable } from "../model/deletion";
import { DeleteDialog } from "./DeleteDialog";

export function DeleteRow(props: {
  kind: Deletable;
  item: { id: string; name: string };
  onDeleted: () => void;
}) {
  const [open, setOpen] = createSignal(false);
  return (
    <>
      <SettingRow
        icon={<Trash />}
        title={
          props.kind === "wallet" ? "Excluir carteira" : "Excluir organização"
        }
        description={
          props.kind === "wallet"
            ? "Ela para na hora. Você tem 30 dias para restaurar."
            : "Ela e as carteiras dela param na hora. Você tem 30 dias para restaurar."
        }
      >
        <Button
          variant="outline"
          class="border-destructive/40 text-destructive hover:bg-destructive/10 hover:text-destructive dark:text-destructive-foreground dark:hover:text-destructive-foreground"
          onClick={() => setOpen(true)}
        >
          Excluir…
        </Button>
      </SettingRow>
      <Show when={open()}>
        <DeleteDialog
          kind={props.kind}
          item={props.item}
          close={() => setOpen(false)}
          onDeleted={() => {
            setOpen(false);
            props.onDeleted();
          }}
        />
      </Show>
    </>
  );
}
