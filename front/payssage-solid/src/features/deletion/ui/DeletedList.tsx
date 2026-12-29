import { For, Show } from "solid-js";
import { dateText } from "@/shared/lib/dates";
import { SectionHeader } from "@/shared/ui/SectionHeader";
import { erasedAt } from "../model/deletion";
import { RestoreButton } from "./RestoreButton";

/** The wallets that can still come back. With none deleted, it takes no space. */
export function DeletedList(props: {
  items: readonly { id: string; name: string; deleted_at: string | null }[];
  /** Only the owner brings them back. The others just see that they are there. */
  mayRestore: boolean;
}) {
  return (
    <Show when={props.items.length}>
      <section class="mt-8">
        <SectionHeader
          title="Excluídas"
          description="Não recebem pagamentos. Restaurar traz tudo como era."
        />
        <ul class="divide-y divide-border rounded-xl border border-border bg-card text-sm">
          <For each={props.items}>
            {(item) => (
              <li class="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:px-5">
                <div class="min-w-44 flex-1">
                  <p class="truncate font-medium" title={item.name}>
                    {item.name}
                  </p>
                  <Show when={item.deleted_at}>
                    {(at) => (
                      <p class="mt-0.5 text-[13px] text-muted-foreground">
                        Apagada para sempre em {dateText(erasedAt(at()))}
                      </p>
                    )}
                  </Show>
                </div>
                <Show when={props.mayRestore}>
                  <RestoreButton kind="wallet" item={item} />
                </Show>
              </li>
            )}
          </For>
        </ul>
      </section>
    </Show>
  );
}
