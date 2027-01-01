import { Link } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { ChartPanel, Skeleton } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import CircleCheck from "~icons/lucide/circle-check";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { useAttention } from "../api/useAttention";

/** What is waiting for someone in the wallet, each with the page to solve it. */
export function AttentionPanel(props: { wallet: Wallet; class?: string }) {
  const { search } = useConsoleWorkspace();
  const { pending, incomplete, items } = useAttention(props.wallet);
  return (
    <ChartPanel title="Precisa de você" class={props.class}>
      <Show
        when={!pending()}
        fallback={
          <div role="status" aria-label="Carregando pendências…" class="late">
            <Skeleton class="h-11 w-full rounded-lg" />
          </div>
        }
      >
        <ul class="-mx-2 -my-1.5">
          <Show when={incomplete()}>
            <li role="status" class="px-2 py-2 text-sm text-muted-foreground">
              Verificação incompleta. Algumas pendências podem não aparecer.
            </li>
          </Show>
          <For
            each={items()}
            fallback={
              <Show when={!incomplete()}>
                <li class="flex items-center gap-2.5 px-2 py-1.5 text-[13px] text-muted-foreground">
                  <CircleCheck
                    class="size-4 shrink-0 text-success"
                    aria-hidden="true"
                  />
                  Nada pendente. Disputas, vendedores e webhooks estão em ordem.
                </li>
              </Show>
            }
          >
            {(item) => (
              <li>
                <Link
                  to={item.link.to}
                  search={{
                    org: search().org,
                    wallet: props.wallet.id,
                    ...item.link.search,
                  }}
                  class="flex items-center gap-2.5 rounded-lg px-2 py-1.5 transition-colors hover:bg-foreground/5 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                >
                  <span
                    aria-hidden="true"
                    class="size-2 shrink-0 rounded-full bg-warning"
                  />
                  <span class="min-w-0 flex-1">
                    <span class="block truncate text-[13px] font-medium">
                      {item.title}
                    </span>
                    <span class="block truncate text-xs text-muted-foreground">
                      {item.detail}
                    </span>
                  </span>
                  <ArrowRight
                    class="size-4 shrink-0 text-muted-foreground"
                    aria-hidden="true"
                  />
                </Link>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </ChartPanel>
  );
}
