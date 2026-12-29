import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { sellerReportQuery, sellersQuery } from "@/features/sellers/api";
import { sellerSearch } from "@/features/sellers/model/seller";
import { Sellers } from "@/features/sellers/ui/Sellers";
import { readPeriod } from "@/features/transactions/model/period";
import { dateFilters } from "@/features/transactions/model/transactions";

export const Route = createFileRoute("/admin/sellers")({
  validateSearch: sellerSearch,
  loaderDeps: walletDeps,
  loader: ({ context, deps, location }) =>
    walletLoader((actorId, wallet) => [
      sellersQuery(actorId, wallet),
      sellerReportQuery(
        actorId,
        wallet,
        dateFilters(readPeriod(sellerSearch.parse(location.search))),
      ),
    ])({ context, deps }),
  component: () => (
    <WalletPage
      title="Vendedores"
      description="Quem recebe o dinheiro de cada pagamento, na própria conta do provedor."
    >
      {(wallet) => <Sellers wallet={wallet} />}
    </WalletPage>
  ),
});
