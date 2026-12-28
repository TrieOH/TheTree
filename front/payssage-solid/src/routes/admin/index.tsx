import { createFileRoute, Link } from "@tanstack/solid-router";
import { buttonVariants, PageHeader, EmptyState } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { WalletState } from "@/features/admin/shell/WalletState";
import { WalletSummary } from "@/features/wallets/ui/WalletSummary";
import ArrowRight from "~icons/lucide/arrow-right";

export const Route = createFileRoute("/admin/")({ component: Overview });

function Overview() {
  const { search, wallet, organization } = useConsoleWorkspace();
  return (
    <>
      <PageHeader
        title="Visão geral"
        description={search().org ? organization()?.name : "Conta pessoal"}
        actions={
          <Link
            class={buttonVariants({ variant: "outline", size: "sm" })}
            to="/admin/wallets"
            search={search()}
          >
            Ver carteiras <ArrowRight class="size-4" />
          </Link>
        }
      />
      <WalletState>
        <Show
          when={wallet()}
          fallback={
            <EmptyState
              title="Carteira indisponível"
              description="Selecione outra carteira no menu acima."
            />
          }
        >
          {(current) => <WalletSummary wallet={current()} />}
        </Show>
      </WalletState>
    </>
  );
}
