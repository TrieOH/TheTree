import { useMutation } from "@trieoh/front-core-solid";
import { Button } from "@trieoh/ui-solid";
import Download from "~icons/lucide/download";
import { act, ask } from "@/shared/lib/act";
import { saveText } from "@/shared/lib/download";

/** Saves a CSV that the API makes on the spot. */
export function SaveFileButton(props: {
  /** Of the file, without the ending. */
  name: string;
  load: () => Promise<string>;
  onSaved?: () => void;
  class?: string;
}) {
  const file = useMutation({ mutationFn: () => props.load() });
  const save = () =>
    act(
      ask(
        () => file.mutateAsync(),
        "Não foi possível exportar. Tente de novo.",
      ),
      {
        after: (text) => {
          saveText(`${props.name}.csv`, text);
          props.onSaved?.();
        },
      },
    );
  return (
    <Button
      variant="outline"
      class={props.class}
      disabled={file.result().isPending}
      onClick={() => void save()}
    >
      <Download class="size-4" />
      {file.result().isPending ? "Exportando…" : "Exportar CSV"}
    </Button>
  );
}
