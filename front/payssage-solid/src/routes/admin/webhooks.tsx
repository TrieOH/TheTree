import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { endpointsQuery } from "@/features/webhooks/api";
import { webhookSearch } from "@/features/webhooks/model/webhooks";
import { Webhooks } from "@/features/webhooks/ui/Webhooks";

export const Route = createFileRoute("/admin/webhooks")({
  validateSearch: webhookSearch,
  loaderDeps: walletDeps,
  loader: walletLoader((actorId, wallet) => [endpointsQuery(actorId, wallet)]),
  component: () => (
    <WalletPage
      title="Webhooks"
      description="O Payssage avisa o seu app quando algo muda, e tenta de novo se ele não responder."
    >
      {(wallet) => <Webhooks wallet={wallet} />}
    </WalletPage>
  ),
});
