import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { groupsQuery } from "@/features/groups/api";
import { groupSearch } from "@/features/groups/model/group";
import { Groups } from "@/features/groups/ui/Groups";

export const Route = createFileRoute("/admin/groups")({
  validateSearch: groupSearch,
  loaderDeps: walletDeps,
  loader: walletLoader((actorId, wallet) => [groupsQuery(actorId, wallet)]),
  component: () => (
    <WalletPage
      title="Grupos"
      description="Pagamentos juntos dentro da carteira, como os de um evento, com o total de cada grupo."
    >
      {(wallet) => <Groups wallet={wallet} />}
    </WalletPage>
  ),
});
