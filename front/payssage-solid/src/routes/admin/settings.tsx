import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { WalletSettings } from "@/features/wallets/ui/WalletSettings";

export const Route = createFileRoute("/admin/settings")({
  loaderDeps: walletDeps,
  loader: walletLoader(() => []),
  component: () => (
    <WalletPage
      title="Configurações"
      description="Valem para os novos pagamentos desta carteira."
    >
      {(wallet) => <WalletSettings wallet={wallet} />}
    </WalletPage>
  ),
});
