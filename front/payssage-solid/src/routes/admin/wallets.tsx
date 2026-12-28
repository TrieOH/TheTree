import { createFileRoute, Link } from "@tanstack/solid-router";
import { PageHeader } from "@trieoh/ui-solid";
import { For } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { WalletState } from "@/features/admin/shell/WalletState";
import { Environment } from "@/features/admin/shell/WorkspaceHeader";
export const Route = createFileRoute("/admin/wallets")({ component: Wallets });

function Wallets() {
  const { search, wallets } = useConsoleWorkspace();
  return (
    <>
      <PageHeader
        title="Carteiras"
        description="Selecione uma carteira para ver os detalhes."
      />
      <WalletState>
        <ul class="divide-y divide-border rounded-xl border border-border bg-card">
          <For each={wallets().data}>
            {(w) => (
              <li>
                <Link
                  to="/admin"
                  search={{ org: search().org, wallet: w.id }}
                  class="flex items-center gap-3 px-4 py-5 hover:bg-muted sm:px-6"
                >
                  <div class="min-w-0 flex-1">
                    <p class="font-semibold">{w.name}</p>
                    <code class="text-xs text-muted-foreground wrap-anywhere">
                      {w.id}
                    </code>
                  </div>
                  <Environment sandbox={w.sandbox} />
                  <ArrowRight class="size-4 shrink-0" />
                </Link>
              </li>
            )}
          </For>
        </ul>
      </WalletState>
    </>
  );
}
