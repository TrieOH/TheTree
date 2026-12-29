import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { AdminNotFound } from "@/features/admin/shell/AdminNotFound";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { sellersQuery } from "@/features/sellers/api";
import { testMode } from "@/features/testmode/model/enabled";
import { Simulator } from "@/features/testmode/ui/Simulator";

export const Route = createFileRoute("/admin/simulator")({
  loaderDeps: walletDeps,
  loader: walletLoader((actorId, wallet) =>
    testMode ? [sellersQuery(actorId, wallet)] : [],
  ),
  component: () =>
    testMode ? (
      <WalletPage
        title="Simulador de pagamentos"
        description="Só existe com o Payssage em Test Mode. Crie um pagamento em qualquer status para testar o seu app."
      >
        {(wallet) => <Simulator wallet={wallet} />}
      </WalletPage>
    ) : (
      <AdminNotFound />
    ),
});
