import { createFileRoute, useSearch } from "@tanstack/solid-router";
import { Tabs } from "@trieoh/ui-solid";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { disputesQuery, refundsQuery } from "@/features/refunds/api";
import { refundSearch } from "@/features/refunds/model/refunds";
import { MoneyBack } from "@/features/refunds/ui/MoneyBack";
import { useChangeSearch } from "@/shared/lib/use-change-search";

const views = [
  { id: "refunds", label: "Devoluções" },
  { id: "disputes", label: "Disputas" },
] as const;

export const Route = createFileRoute("/admin/refunds")({
  validateSearch: refundSearch,
  loaderDeps: walletDeps,
  loader: walletLoader((wallet) => [
    refundsQuery(wallet),
    disputesQuery(wallet),
  ]),
  component: RefundsPage,
});

function RefundsPage() {
  const search = useSearch({ from: "/admin/refunds" });
  const change = useChangeSearch(search);
  return (
    <WalletPage
      title="Devoluções"
      description="O dinheiro que voltou para compradores, a pedido ou por disputa no banco."
      tabs={
        <Tabs
          ariaLabel="Devoluções ou disputas"
          items={views}
          value={search().view === "disputes" ? "disputes" : "refunds"}
          onChange={(view) =>
            change({
              view: view === "disputes" ? view : undefined,
              status: undefined,
            })
          }
        />
      }
    >
      {(wallet) => <MoneyBack wallet={wallet} />}
    </WalletPage>
  );
}
