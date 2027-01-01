import { createFileRoute } from "@tanstack/solid-router";
import { EmptyState } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { AdminPage, pageWidth } from "@/features/admin/shell/AdminPage";
import { WalletState } from "@/features/admin/shell/WalletState";
import { reportQuery } from "@/features/transactions/api";
import { readScope } from "@/features/transactions/model/search";
import { FinancialOverview } from "@/features/transactions/ui/FinancialOverview";
import { WalletSummary } from "@/features/wallets/ui/WalletSummary";

export const Route = createFileRoute("/admin/")({
  loaderDeps: walletDeps,
  loader: walletLoader((wallet) => [reportQuery(wallet, readScope({}))]),
  component: Overview,
});

function Overview() {
  const { wallet } = useConsoleWorkspace();
  return (
    <Show
      when={wallet()}
      keyed
      fallback={
        <AdminPage
          title="Visão geral"
          description="Resumo da carteira, o que precisa de atenção e últimos movimentos."
        >
          <WalletState>
            <EmptyState
              glow={false}
              title="Carteira indisponível"
              description="Selecione outra carteira no menu acima."
            />
          </WalletState>
        </AdminPage>
      }
    >
      {(current) => (
        <>
          <WalletSummary wallet={current} />
          <div class={pageWidth + " py-4 sm:py-5"}>
            <FinancialOverview wallet={current} />
          </div>
        </>
      )}
    </Show>
  );
}
