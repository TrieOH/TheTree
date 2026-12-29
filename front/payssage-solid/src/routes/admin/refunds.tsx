import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { disputesQuery, refundsQuery } from "@/features/refunds/api";
import { refundSearch } from "@/features/refunds/model/refunds";
import { MoneyBack } from "@/features/refunds/ui/MoneyBack";

export const Route = createFileRoute("/admin/refunds")({
  validateSearch: refundSearch,
  loaderDeps: walletDeps,
  loader: walletLoader((actorId, wallet) => [
    refundsQuery(actorId, wallet),
    disputesQuery(actorId, wallet),
  ]),
  component: () => (
    <WalletPage
      title="Devoluções"
      description="O dinheiro que voltou para compradores, a pedido ou por disputa no banco."
    >
      {(wallet) => <MoneyBack wallet={wallet} />}
    </WalletPage>
  ),
});
