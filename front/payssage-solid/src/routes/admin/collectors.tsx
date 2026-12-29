import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { collectorsQuery } from "@/features/collectors/api";
import { collectorSearch } from "@/features/collectors/model/collector";
import { Collectors } from "@/features/collectors/ui/Collectors";

export const Route = createFileRoute("/admin/collectors")({
  validateSearch: collectorSearch,
  loaderDeps: walletDeps,
  loader: walletLoader((actorId, wallet) => [collectorsQuery(actorId, wallet)]),
  component: () => (
    <WalletPage
      title="Apps do provedor"
      description="O app por onde esta carteira vende. A sua taxa vai para o dono dele."
    >
      {(wallet) => <Collectors wallet={wallet} />}
    </WalletPage>
  ),
});
