import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { listWalletKeysQuery } from "@gen/queries";
import { Keys } from "@/features/keys/ui/Keys";

export const Route = createFileRoute("/admin/keys")({
  loaderDeps: walletDeps,
  loader: walletLoader((wallet) => [listWalletKeysQuery(wallet.id)]),
  component: () => (
    <WalletPage
      title="Chaves"
      description="O acesso dos seus apps a esta carteira. Cada chave vale só para ela."
    >
      {(wallet) => <Keys wallet={wallet} />}
    </WalletPage>
  ),
});
