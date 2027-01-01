import { Button } from "@trieoh/ui-solid";
import { untrack } from "solid-js";
import Undo from "~icons/lucide/archive-restore";
import { act, ask } from "@/shared/lib/act";
import { useRestore } from "../api";
import type { Deletable } from "../model/deletion";

export function RestoreButton(props: {
  kind: Deletable;
  item: { id: string; name: string };
}) {
  const restore = useRestore(untrack(() => props.kind));
  function run() {
    const { id, name } = props.item;
    return act(
      ask(
        () => restore.mutateAsync(id),
        "Não foi possível restaurar. Tente de novo.",
      ),
      { done: `${name} está de volta, como era antes.` },
    );
  }
  return (
    <Button
      size="sm"
      variant="outline"
      aria-label={`Restaurar ${props.item.name}`}
      disabled={restore.result().isPending}
      onClick={() => void run()}
    >
      <Undo class="size-4" />
      Restaurar
    </Button>
  );
}
