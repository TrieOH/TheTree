import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { keysQuery } from "@/features/keys/api";
import { Keys } from "@/features/keys/ui/Keys";

export const Route = createFileRoute("/admin/keys")({
  loaderDeps: walletDeps,
  loader: walletLoader((actorId, wallet) => [keysQuery(actorId, wallet)]),
  component: () => (
    <WalletPage
      title="Chaves"
      description="O acesso dos seus apps a esta carteira. Cada chave vale só para ela."
    >
      {(wallet) => <Keys wallet={wallet} />}
    </WalletPage>
  ),
});
